"""Stepped vector environment: training rooms that advance only when stepped.

`SteppedVecEnv` implements Stable-Baselines3's `VecEnv` over the server's
stepped rooms. Every room advances by the same number of 20 ms ticks per
step, and one `POST /api/training/step` request steps every room at once,
carrying the agent's events (its controls through the control mapping) and
each opponent's events for each room (see `bot.gym.opponents`).

The environment is synchronous and owns one `httpx.Client`. Nothing in it
uses asyncio.

One env step is one decision of the agent. With `decision_steps` above 1 a
decision spans that many server steps, each its own request: the agent's
controls go through the control mapping on the first only, and it sends nothing
on the rest, as a live bot sends nothing between decisions. The opponents still
choose events on every server step. The env step's reward is the sum of its
server steps' rewards, and episode limits and lengths count server steps.

Episode ends follow SB3's auto-reset convention: an env whose episode ended
is reset within the same `step_wait`, with one extra request that resets
only the ended rooms. The returned observation is the new episode's first;
`infos[i]["terminal_observation"]` holds the ended episode's last and
`infos[i]["TimeLimit.truncated"]` says whether it was cut off by the time
limit rather than terminated. A room whose episode ends inside a decision takes
the decision's remaining server steps without the agent's events, and their
results are ignored: the terminal observation, reward and info are those of the
server step the episode ended on. `infos[i]["episode"]` holds the ended episode's
return (`r`), length in server steps (`l`), kills, deaths, outcome (`win`, `loss` or
`draw`, see `TerminationTracker.outcome`) and its cause (`arrow`, `stomp`, `other`
for a death no opponent is credited with, or None for a draw or a free-for-all won
without a kill), whether it was a trade, and the agent's catches, shots, dashes and
arrow pickups.

The rooms are created with the run's room settings (`RoomSettings`): room i plays
the i-th of its maps, round-robin, for the whole run.

With `scenarios` (`ScenarioSpec`) instead, the rooms draw their scenarios from
a deck (`ScenarioDeck`), built from the server's maps (`GET /api/maps`) and dealt
in an order that derives from the run seed. Each room takes a card when it is
created, and again after every `scenario_episodes` of its episodes: it is closed
and created again with the new scenario in the auto-reset path, before the reset
request. The new room continues the env's episode count, so its seeds do not
repeat earlier episodes'. `infos[i]["episode"]["scenario"]` holds the
scenario each episode was played with.

With `room_scenarios` instead of a deck, each room plays a list of scenarios given
up front, one episode each, in order, and keeps its last one after the list ends.
A room is closed and created again only when its next scenario differs from its
current one. A champion gate deals its cards this way.

With a teammate and two opponents the rooms have teams, two against two. Each
episode draws which of the four players the agent is; its teammate is the other
player of its team, which plays as an opponent does, and its opponents those of
the other team. The episode ends when the agent or the whole other team is dead.

With `TerminationConfig.kill_target` the rooms play **kill-target matches**, 1v1 or
free-for-all: the dead respawn, and the first player to the target wins. With
`disable_respawn_timer` a player killed inside a server step is alive again when it
ends, so no state shows the death, but the server has let go of its keys. The env
reads the deaths from the player stats: it counts the agent's jump, dive and dash as
released, and tells each opponent that listens (`DeathListener`) which of its players
died, so a held one is pressed again at the player's next decision.

A game can bring its learner itself (`DrawsLearner`), such as an enemy of the quest. Then
every player that joins is an opponent, the room's creator the first of them, and the
seed draws the learner at each reset. The room's other actors are those of its first
reset; `opponent` and `extra_opponents` play the players as ever.

Errors stop the run. A step is not idempotent (replaying one advances the
room twice), so a step request is sent exactly once and any failure, room
error or unexpected sim time raises `SteppedEnvError`. Room creation and
joining retry only a request that never reached the server (a connection
refused or timed out, or no free connection in the pool). Any other transport
error may hide a create or join the server handled, whose retry would leave an
orphan room or join a second opponent, so it raises `SteppedEnvError` too. A
step result that holds a player the env did not join, in its object states or
its player stats, also stops the run, as does an actor that the room did not have at its
first reset, or a result without the learner.

Usage:
    from bot.gym import SteppedVecEnv

    env = SteppedVecEnv(num_envs=8, http_url="http://localhost:4000", seed=0)
    obs = env.reset()
    obs, rewards, dones, infos = env.step(actions)
    env.close()
"""

from __future__ import annotations

import logging
import time
import uuid
from collections.abc import Sequence
from dataclasses import dataclass, field
from typing import Any

import httpcore
import httpx
import numpy as np
from gymnasium import spaces
from numpy.typing import NDArray
from pydantic import ValidationError
from stable_baselines3.common.vec_env.base_vec_env import (
    VecEnv,
    VecEnvIndices,
    VecEnvObs,
    VecEnvStepReturn,
)

from bot.adapter import (
    Controls,
    DrawsLearner,
    Event,
    GameAdapter,
    Seats,
    State,
    Stats,
)
from bot.game import GAME
from bot.gym.opponents import (
    DeathListener,
    Opponent,
    seed_or_random,
    stationary_opponent,
)
from bot.models import (
    DEFAULT_TICKS_PER_STEP,
    MAX_TICKS_PER_STEP,
    TICK_MS,
    CreateGameResponse,
    GetMapsResponse,
    JoinGameResponse,
    RoomSettings,
)
from bot.models.scenarios import (
    DEFAULT_SCENARIO_EPISODES,
    Scenario,
    ScenarioDeck,
    ScenarioSpec,
    build_scenarios,
)
from bot.teams import TEAM_SIZE

logger = logging.getLogger(__name__)


DEFAULT_MAX_EPISODE_STEPS: int = 750
"""Default episode limit: 60 s of sim time at the default ticks per step."""

SETUP_RETRY_BACKOFF_SEC: float = 0.1
"""First backoff between setup retries; it doubles on each attempt."""

UNSENT_REQUEST_ERRORS: tuple[type[httpx.HTTPError], ...] = (
    httpx.ConnectError,
    httpx.ConnectTimeout,
    httpx.PoolTimeout,
)
"""Transport errors that show a request never reached the server, the only ones
a setup request retries."""

TRAINING_STEP_API_FLAG: str = "TRAINING_STEP_API_ENABLED"
"""Server environment variable that enables stepped rooms and the step API."""

STEP_ENDPOINT: str = "/api/training/step"

MAPS_ENDPOINT: str = "/api/maps"

CLOSE_TIMEOUT_SEC: float = 5.0
"""Seconds `SteppedVecEnv.close` waits for the server to close its rooms."""


_SEAT_STREAM: int = 2
"""Keeps the draws of the agent's seat apart from the room's own."""

JOIN_TEAMS: tuple[int, ...] = (2, 1, 2)
"""The team each player joins a room with teams on, in join order; its creator is
on team 1, so the join positions alternate teams as the spawns are handed out."""

TEAMS_REFUSED_HINT: str = (
    "The game server may predate stepped teams (teams in a stepped room); "
    "rebuild it from this checkout"
)
"""Added to the error of a create with teams that the server refuses."""


class SteppedEnvError(RuntimeError):
    """The stepped environment cannot continue; training must stop."""


class TrainingStepAPIDisabledError(SteppedEnvError):
    """The server does not offer stepped rooms or the training step API."""

    def __init__(self, detail: str) -> None:
        super().__init__(
            f"The game server does not have the training step API enabled; start "
            f"it with {TRAINING_STEP_API_FLAG}=true ({detail})"
        )


class RoomStepError(SteppedEnvError):
    """The step response carried an error code for a room."""

    def __init__(self, room_id: str, error_code: str, message: str) -> None:
        super().__init__(
            f"Room {room_id} failed to step with error code '{error_code}': {message}"
        )
        self.room_id = room_id
        self.error_code = error_code


class SimTimeMismatchError(SteppedEnvError):
    """A room's sim time did not advance by exactly one step."""

    def __init__(self, room_id: str, expected_ms: int, actual_ms: int) -> None:
        super().__init__(
            f"Room {room_id} reported simTimeMs {actual_ms}, expected {expected_ms} "
            f"(the previous value plus one step)"
        )
        self.room_id = room_id
        self.expected_ms = expected_ms
        self.actual_ms = actual_ms


class _CoalescingStream(httpcore.NetworkStream):
    """A network stream that sends a request's writes in one piece.

    httpcore writes a request's headers and its body separately. Some
    receivers (Docker Desktop's port proxy among them) hold the second
    segment for a delayed ACK, about 40 ms per request, which caps a stepped
    environment far below its throughput floor. Writes are buffered and sent
    together when the response is first read.
    """

    def __init__(self, inner: httpcore.NetworkStream) -> None:
        self._inner = inner
        self._pending: list[bytes] = []

    def _flush(self, timeout: float | None) -> None:
        if self._pending:
            data = b"".join(self._pending)
            self._pending.clear()
            self._inner.write(data, timeout)

    def write(self, buffer: bytes, timeout: float | None = None) -> None:
        if buffer:
            self._pending.append(buffer)

    def read(self, max_bytes: int, timeout: float | None = None) -> bytes:
        self._flush(timeout)
        return self._inner.read(max_bytes, timeout)

    def close(self) -> None:
        self._pending.clear()
        self._inner.close()

    def start_tls(
        self,
        ssl_context: Any,
        server_hostname: str | None = None,
        timeout: float | None = None,
    ) -> httpcore.NetworkStream:
        self._flush(timeout)
        return _CoalescingStream(
            self._inner.start_tls(ssl_context, server_hostname, timeout)
        )

    def get_extra_info(self, info: str) -> Any:
        return self._inner.get_extra_info(info)


class _CoalescingBackend(httpcore.NetworkBackend):
    """httpcore's synchronous backend, with streams that coalesce writes."""

    def __init__(self) -> None:
        self._inner = httpcore.SyncBackend()

    def connect_tcp(
        self,
        host: str,
        port: int,
        timeout: float | None = None,
        local_address: str | None = None,
        socket_options: Any = None,
    ) -> httpcore.NetworkStream:
        return _CoalescingStream(
            self._inner.connect_tcp(host, port, timeout, local_address, socket_options)
        )

    def connect_unix_socket(
        self,
        path: str,
        timeout: float | None = None,
        socket_options: Any = None,
    ) -> httpcore.NetworkStream:
        return _CoalescingStream(
            self._inner.connect_unix_socket(path, timeout, socket_options)
        )

    def sleep(self, seconds: float) -> None:
        self._inner.sleep(seconds)


class CoalescingTransport(httpx.HTTPTransport):
    """httpx's default transport, sending each request in a single write.

    httpx offers no hook for httpcore's network backend, so the connection
    pool it builds is replaced with one on a coalescing backend; requests
    still go through httpx's own request mapping and exception handling.
    """

    def __init__(self) -> None:
        super().__init__()
        # Close the pool httpx built before replacing it, and keep httpx's
        # default connection limits on the replacement.
        if isinstance(self._pool, httpcore.ConnectionPool):
            self._pool.close()
        self._pool = httpcore.ConnectionPool(
            max_connections=100,
            max_keepalive_connections=20,
            keepalive_expiry=5.0,
            network_backend=_CoalescingBackend(),
        )


def check_decision_ticks(game: DrawsLearner, decision_ticks: int) -> None:
    """Refuse a decision interval at which the server would stop following the learner
    between two decisions.

    Raises:
        ValueError: Naming the limit
    """
    limit = game.max_decision_ticks
    if decision_ticks > limit:
        raise ValueError(
            f"A decision every {TICK_MS * decision_ticks} ms ({decision_ticks} ticks) is "
            f"above the limit of {TICK_MS * limit} ms ({limit} ticks): the server ends "
            "the control of an actor soon after its last input"
        )


def derive_seed(run_seed: int, env_index: int, episode: int) -> int:
    """Room seed for one env's episode, derived only from the run seed."""
    state = np.random.SeedSequence([run_seed, env_index, episode]).generate_state(
        1, dtype=np.uint32
    )
    return int(state[0])


@dataclass
class _Room:
    """One env's stepped room and its episode state."""

    room_id: str
    room_code: str
    room_password: str
    # Empty until the first reset draws it, in a game that brings its learner
    agent_id: str
    # The token of the player who created the room, which steps it for everybody
    agent_token: str
    canvas_size_x: int
    canvas_size_y: int
    opponent_ids: list[str] = field(default_factory=list)
    # The agent's teammate in a room with teams, else None
    teammate_id: str | None = None
    # The team each player joined, by player ID, in a room with teams; else empty
    teams: dict[str, int] = field(default_factory=dict)
    # The scenario the room was created with
    scenario: Scenario | None = None
    # The env's episode count when the room was created: its first episode's
    first_episode: int = 0
    # Every player, in the order they joined, which is the order the server
    # places them in. Unlike agent_id and opponent_ids it never changes.
    player_ids: list[str] = field(default_factory=list)
    # The actors that are not players, in a game that brings its learner, as the room's
    # first reset reported them; None before it
    other_actor_ids: list[str] | None = None
    sim_time_ms: int = 0
    episode: int = 0
    episode_steps: int = 0
    episode_return: float = 0.0
    state: State | None = None
    # What the control mapping starts from, and what the agent chose. Set by a reset
    previous_controls: Controls = None
    chosen_controls: Controls = None

    @property
    def seats(self) -> Seats:
        return Seats(self.agent_id, tuple(self.opponent_ids), self.teammate_id)


class SteppedVecEnv(VecEnv):
    """SB3 vector environment over the server's stepped training rooms.

    Each env is one stepped room holding the agent and one opponent player, or
    several with `extra_opponents`. Such a room is a free-for-all: the dead stay
    dead, unless the rooms play to a kill target, and by default the last one
    standing wins. Which of the players the
    agent is, is drawn for each episode. With a `teammate` and two opponents the
    room has teams, two against two: the agent and its teammate against the
    other team, whose last one standing ends the episode.
    The action space, the observation, built with the room's sim time, the reward
    and the end of an episode are the game's (`GameAdapter`).
    """

    def __init__(
        self,
        num_envs: int,
        http_url: str,
        *,
        seed: int | None = None,
        ticks_per_step: int = DEFAULT_TICKS_PER_STEP,
        decision_steps: int = 1,
        map_type: str | None = None,
        room_settings: RoomSettings | None = None,
        scenarios: ScenarioSpec | None = None,
        scenario_episodes: int = DEFAULT_SCENARIO_EPISODES,
        room_scenarios: Sequence[Sequence[Scenario]] | None = None,
        max_episode_steps: int = DEFAULT_MAX_EPISODE_STEPS,
        disable_respawn_timer: bool = True,
        opponent: Opponent = stationary_opponent,
        extra_opponents: Sequence[Opponent] = (),
        teammate: Opponent | None = None,
        room_name_prefix: str = "Training",
        player_name: str = "MLBot",
        opponent_name: str = "Opponent",
        reward_config: Any | None = None,
        termination_config: Any | None = None,
        observation_config: Any | None = None,
        game: GameAdapter = GAME,
        request_timeout: float = 30.0,
        setup_retries: int = 3,
        transport: httpx.BaseTransport | None = None,
    ) -> None:
        """Create the environment. Rooms are created on the first reset.

        Args:
            num_envs: Number of rooms stepped together
            http_url: Base URL of the game server's HTTP API
            seed: Run seed; every room's seed derives from it (random if None)
            ticks_per_step: 20 ms ticks each server step advances
            decision_steps: Server steps one env step (one decision of the
                agent) spans; ticks_per_step x decision_steps is at most
                MAX_TICKS_PER_STEP
            map_type: Map of every room; the same as room_settings with only
                map_type, and not allowed with room_settings
            room_settings: What the rooms are created with (`RoomSettings`):
                room i plays the i-th of its maps, round-robin (the default
                map when neither this nor map_type is given)
            scenarios: The scenarios the rooms draw from a deck, in place of
                fixed room settings; not allowed with map_type or room_settings
                other than the default ones
            scenario_episodes: Episodes a room plays in one scenario before it
                takes the next card, with scenarios
            room_scenarios: Each room's scenarios, one episode each in order, in
                place of a deck: room i plays room_scenarios[i] and keeps its last
                scenario after it. Not allowed with map_type or room_settings
                other than the default ones
            max_episode_steps: Server steps before an episode is truncated, unless
                termination_config sets its own limit
            disable_respawn_timer: Respawn killed players within the tick
            opponent: Chooses the opponent's events each server step; reset for an
                env whenever that env's episode ends
            extra_opponents: Choose the events of further opponent players, one
                player each. They must not share state with each other or with
                `opponent`
            teammate: Chooses the events of one player on the agent's team, in a
                2v2 room with teams; needs exactly two opponents (opponent and
                one extra_opponents entry). It must not share state with them
            room_name_prefix: Prefix of the room names
            player_name: Name prefix of the agent players
            opponent_name: Name prefix of the opponent players
            reward_config: The game's reward configuration
            termination_config: The game's configuration of when an episode ends
            observation_config: The game's observation configuration
            game: The game the rooms play
            request_timeout: Seconds before an HTTP request times out
            setup_retries: Attempts for room creation and joining
            transport: httpx transport (default `CoalescingTransport`), for tests

        Raises:
            ValueError: If num_envs, ticks_per_step, decision_steps, seed or
                setup_retries is out of range, a decision is longer than the game
                follows its learner (`DrawsLearner`), termination_config does not fit the
                players (`GameAdapter.new_match`), both map_type and
                room_settings are given, scenarios or room_scenarios is given
                with either, scenario_episodes is below 1, room_scenarios
                does not hold one non-empty list per room, or a teammate is
                given with other than two opponents
        """
        if num_envs < 1:
            raise ValueError(f"num_envs must be at least 1, got {num_envs}")
        if not 1 <= ticks_per_step <= MAX_TICKS_PER_STEP:
            raise ValueError(
                f"ticks_per_step must be in [1, {MAX_TICKS_PER_STEP}], "
                f"got {ticks_per_step}"
            )
        if decision_steps < 1 or ticks_per_step * decision_steps > MAX_TICKS_PER_STEP:
            raise ValueError(
                f"decision_steps must be at least 1, with ticks_per_step x "
                f"decision_steps at most {MAX_TICKS_PER_STEP}, got {decision_steps} "
                f"at {ticks_per_step} ticks per step"
            )
        if isinstance(game, DrawsLearner):
            check_decision_ticks(game, ticks_per_step * decision_steps)
        if seed is not None and seed < 0:
            raise ValueError(f"seed must be non-negative, got {seed}")
        if setup_retries < 1:
            raise ValueError(f"setup_retries must be at least 1, got {setup_retries}")
        if map_type is not None and room_settings is not None:
            raise ValueError(
                "Give map_type or room_settings, not both (room_settings has "
                "map_type and map_types)"
            )
        if (scenarios is not None or room_scenarios is not None) and (
            map_type is not None
            or (room_settings is not None and room_settings != RoomSettings())
        ):
            raise ValueError(
                "Give scenarios or fixed room settings (map_type, room_settings), "
                "not both"
            )
        if room_scenarios is not None and (
            len(room_scenarios) != num_envs or not all(room_scenarios)
        ):
            raise ValueError(
                f"room_scenarios must hold a non-empty list for each of the "
                f"{num_envs} rooms"
            )
        if scenario_episodes < 1:
            raise ValueError(
                f"scenario_episodes must be at least 1, got {scenario_episodes}"
            )
        if teammate is not None and len(extra_opponents) != TEAM_SIZE - 1:
            raise ValueError(
                f"A teammate plays a 2v2 room, which needs {TEAM_SIZE} opponents "
                f"(opponent and one extra_opponents entry), got "
                f"{1 + len(extra_opponents)}"
            )

        self.http_url = http_url.rstrip("/")
        self.ticks_per_step = ticks_per_step
        self.step_ms = TICK_MS * ticks_per_step
        self.decision_steps = decision_steps
        self.room_settings = room_settings or RoomSettings(map_type=map_type)
        self.scenarios = scenarios
        self.scenario_episodes = scenario_episodes
        self.room_scenarios = (
            None if room_scenarios is None else [list(r) for r in room_scenarios]
        )
        self._deck: ScenarioDeck | None = None
        self.disable_respawn_timer = disable_respawn_timer
        self.opponents: list[Opponent] = [opponent, *extra_opponents]
        self.teammate = teammate
        self.room_name_prefix = room_name_prefix
        self.player_name = player_name
        self.opponent_name = opponent_name
        self.setup_retries = setup_retries
        self.render_mode: str | None = None
        self.run_seed = seed_or_random(seed)

        self.game = game
        self._brings_learner = game if isinstance(game, DrawsLearner) else None
        self._observer = game.new_observer(observation_config)
        self._match = game.new_match(
            reward_config,
            termination_config,
            opponents=len(self.opponents),
            teammate=teammate is not None,
            max_episode_steps=max_episode_steps,
        )
        self._scorers = [self._match.new_scorer() for _ in range(num_envs)]

        self._session = uuid.uuid4().hex[:8]
        self._client = httpx.Client(
            base_url=self.http_url,
            timeout=request_timeout,
            transport=transport or CoalescingTransport(),
        )
        self._rooms: list[_Room] = []
        # Every room created, also one whose setup failed later, for close()
        self._created_rooms: list[_Room] = []
        self._actions: NDArray[np.int64] | None = None
        self._start_time = time.monotonic()

        super().__init__(
            num_envs,
            self._observer.observation_space(),
            spaces.MultiDiscrete(list(game.action_dims)),
        )

    # ------------------------------------------------------------------
    # VecEnv interface
    # ------------------------------------------------------------------

    def seed(self, seed: int | None = None) -> Sequence[int | None]:
        """Set the run seed; it takes effect for episodes started afterwards.

        Room seeds derive from the run seed, the env index and the episode
        number, so SB3's per-env seed list is not used. A scenario deck already
        built is dealt anew in the new seed's order, from its start.
        """
        if seed is not None:
            if seed < 0:
                raise ValueError(f"seed must be non-negative, got {seed}")
            self.run_seed = seed
            if self._deck is not None:
                self._deck = self._deck.reseeded(seed)
        return [self.run_seed + i for i in range(self.num_envs)]

    def reset(self) -> VecEnvObs:
        """Reset every room for a new episode and return the first observations.

        The first call creates the rooms and joins the opponents to each.

        Raises:
            TrainingStepAPIDisabledError: If the server lacks the step API
            SteppedEnvError: If a request or room fails
        """
        if not self._rooms:
            if (
                self.scenarios is not None
                and self.room_scenarios is None
                and self._deck is None
            ):
                self._deck = self._build_deck(self.scenarios)
            self._rooms = [self._create_room(i) for i in range(self.num_envs)]
        indices = list(range(self.num_envs))
        self._reset_rooms(indices)
        self._reset_seeds()
        self._reset_options()
        return np.stack([self._observe(room) for room in self._rooms])

    def step_async(self, actions: np.ndarray) -> None:
        self._actions = np.asarray(actions)

    def step_wait(self) -> VecEnvStepReturn:
        """Step every room through one decision, resetting ended episodes.

        Raises:
            SteppedEnvError: If a step request or any room fails, or a room's
                sim time did not advance by exactly one server step
        """
        actions = self._take_actions()
        rewards = np.zeros(self.num_envs, dtype=np.float32)
        dones = np.zeros(self.num_envs, dtype=np.bool_)
        infos: list[dict[str, Any]] = [{} for _ in range(self.num_envs)]
        for server_step in range(self.decision_steps):
            states = [self._state(room) for room in self._rooms]
            opponent_events = self._opponent_events()
            # The agent decides on the decision's first server step only, and a
            # room whose episode has ended gets none of its events.
            agent_actions = actions if server_step == 0 else None
            entries = self._step_entries(
                states, agent_actions, opponent_events, dones.tolist()
            )
            results = self._post_step(entries)
            for i, result in enumerate(results):
                if dones[i]:
                    # The episode ended earlier in this decision; the room only
                    # keeps pace with the others until it is reset.
                    continue
                room = self._rooms[i]
                reward, terminated, truncated, reason = self._apply_result(i, result)
                rewards[i] += reward
                if terminated or truncated:
                    dones[i] = True
                    infos[i] = self._episode_info(
                        i, self._observe(room), terminated, truncated, reason
                    )

        ended = [i for i in range(self.num_envs) if dones[i]]
        if ended:
            self._recreate_rooms([i for i in ended if self._scenario_due(i)])
            self._reset_rooms(ended)
        return (
            np.stack([self._observe(room) for room in self._rooms]),
            rewards,
            dones,
            infos,
        )

    @property
    def _others(self) -> list[Opponent]:
        """Who plays the players that do not learn: each opponent, then the teammate."""
        if self.teammate is None:
            return self.opponents
        return [*self.opponents, self.teammate]

    @staticmethod
    def _other_ids(room: _Room) -> list[str]:
        """The room's other players, in the order of `_others`."""
        if room.teammate_id is None:
            return room.opponent_ids
        return [*room.opponent_ids, room.teammate_id]

    def _opponent_events(self) -> list[list[list[Event]]]:
        """Every opponent's events for every room, one list per seat, each chosen
        from the state of its room; the teammate's last, if any."""
        sim_times = [r.sim_time_ms for r in self._rooms]
        opponent_events: list[list[list[Event]]] = []
        for seat, opponent in enumerate(self._others):
            player_ids = [self._other_ids(r)[seat] for r in self._rooms]
            states = [self._state(room) for room in self._rooms]
            events = opponent(states, player_ids, sim_times)
            if len(events) != self.num_envs:
                raise ValueError(
                    f"Opponent returned {len(events)} event lists for "
                    f"{self.num_envs} rooms"
                )
            opponent_events.append(events)
        return opponent_events

    def _take_actions(self) -> NDArray[np.int64]:
        """The actions passed to step_async, checked against the env."""
        if self._actions is None:
            raise RuntimeError("step_async must be called before step_wait")
        if not self._rooms:
            raise RuntimeError("reset must be called before step")
        actions = self._actions
        self._actions = None
        if actions.shape != (self.num_envs, len(self.game.action_dims)):
            raise ValueError(
                f"Expected actions of shape ({self.num_envs}, {len(self.game.action_dims)}), "
                f"got {actions.shape}"
            )
        return actions

    def _step_entries(
        self,
        states: list[State],
        actions: NDArray[np.int64] | None,
        opponent_events: list[list[list[Event]]],
        ended: list[bool],
    ) -> list[dict[str, Any]]:
        """One step request entry per room: the agent's, opponents' and
        teammate's events.

        With actions, the agent's controls go through the control mapping for
        each room whose episode has not ended, and the controls in effect
        afterwards become the room's previous controls. Without them (a server
        step after a decision's first) the agent sends nothing.
        """
        game = self.game
        entries: list[dict[str, Any]] = []
        for i, (room, state, *theirs) in enumerate(
            zip(self._rooms, states, *opponent_events, strict=True)
        ):
            ours: list[Event] = []
            if actions is not None and not ended[i]:
                wanted = game.controls_from_action(actions[i])
                ours = game.map_controls(
                    room.previous_controls,
                    wanted,
                    state,
                    room.agent_id,
                    room.sim_time_ms,
                )
                room.previous_controls = game.controls_in_effect(
                    wanted, state, room.agent_id
                )
                room.chosen_controls = wanted
            entry_actions: dict[str, list[dict[str, Any]]] = {}
            if ours:
                entry_actions[room.agent_id] = [game.event_to_json(a) for a in ours]
            for opponent_id, events in zip(self._other_ids(room), theirs, strict=True):
                if events:
                    entry_actions[opponent_id] = [game.event_to_json(a) for a in events]
            entry: dict[str, Any] = {
                "roomId": room.room_id,
                "playerToken": room.agent_token,
            }
            if entry_actions:
                entry["actions"] = entry_actions
            entries.append(entry)
        return entries

    def _apply_result(
        self, env_index: int, result: dict[str, Any]
    ) -> tuple[float, bool, bool, str | None]:
        """Take one room's step result: check its sim time, update its state,
        and score it.

        Returns:
            (reward, terminated, truncated, termination reason)

        Raises:
            SimTimeMismatchError: If the room's sim time did not advance by
                exactly one step
        """
        room = self._rooms[env_index]
        expected = room.sim_time_ms + self.step_ms
        actual = self._sim_time(result)
        if actual != expected:
            raise SimTimeMismatchError(room.room_id, expected, actual)
        room.sim_time_ms = actual
        room.state = self._parse_state(room, result)
        stats = self._player_stats(result)
        score = self._scorers[env_index].score(room.state, stats)
        self._note_deaths(env_index, room, score.died)
        room.episode_steps += 1
        room.episode_return += score.reward
        return score.reward, score.terminated, score.truncated, score.reason

    def _note_deaths(self, env_index: int, room: _Room, died: frozenset[str]) -> None:
        """Let go of the keys of every player that died in the last server step.

        A death releases the keys the server holds, also when the player is alive
        again by the end of the step. The agent's controls in effect are changed
        here; each opponent that listens keeps its own.
        """
        if room.agent_id in died:
            room.previous_controls = self.game.controls_after_death(
                room.previous_controls
            )
        for opponent, player_id in zip(
            self._others, self._other_ids(room), strict=True
        ):
            if player_id in died and isinstance(opponent, DeathListener):
                opponent.on_deaths([env_index])

    def _episode_info(
        self,
        env_index: int,
        terminal_observation: NDArray[np.float32],
        terminated: bool,
        truncated: bool,
        reason: str | None,
    ) -> dict[str, Any]:
        """The info of a step that ended an episode, in SB3's convention."""
        room = self._rooms[env_index]
        return {
            "terminal_observation": terminal_observation,
            "TimeLimit.truncated": bool(truncated and not terminated),
            "termination_reason": reason,
            "episode": {
                "r": room.episode_return,
                "l": room.episode_steps,
                "t": round(time.monotonic() - self._start_time, 6),
                **self._scorers[env_index].episode_info(),
                "scenario": room.scenario.as_info() if room.scenario else None,
            },
        }

    def close(self) -> None:
        """Close the env's rooms on the server, then the HTTP client.

        Open rooms count towards the server's limit on stepped rooms. Closing
        them is best effort and never raises for a failed request: the server
        removes idle rooms on its own, after some minutes.
        """
        rooms, self._created_rooms = self._created_rooms, []
        try:
            if rooms:
                self._close_rooms(rooms)
        finally:
            self._client.close()

    def get_attr(self, attr_name: str, indices: VecEnvIndices = None) -> list[Any]:
        return [getattr(self, attr_name) for _ in self._get_indices(indices)]

    def set_attr(
        self, attr_name: str, value: Any, indices: VecEnvIndices = None
    ) -> None:
        setattr(self, attr_name, value)

    def env_method(
        self,
        method_name: str,
        *method_args: Any,
        indices: VecEnvIndices = None,
        **method_kwargs: Any,
    ) -> list[Any]:
        method = getattr(self, method_name)
        return [
            method(*method_args, **method_kwargs) for _ in self._get_indices(indices)
        ]

    def env_is_wrapped(
        self, wrapper_class: type[Any], indices: VecEnvIndices = None
    ) -> list[bool]:
        return [False for _ in self._get_indices(indices)]

    # ------------------------------------------------------------------
    # Inspection, for tests and evaluation
    # ------------------------------------------------------------------

    @property
    def opponent(self) -> Opponent:
        """The (first) opponent."""
        return self.opponents[0]

    def game_state(self, env_index: int) -> State:
        """The latest game state of one env's room."""
        return self._state(self._rooms[env_index])

    def agent_id(self, env_index: int) -> str:
        """The ID of the agent in one env's room: a player's, or an actor's in a game
        that brings its learner."""
        return self._rooms[env_index].agent_id

    def opponent_id(self, env_index: int) -> str:
        """The (first) opponent's player ID in one env's room."""
        return self._rooms[env_index].opponent_ids[0]

    def opponent_ids(self, env_index: int) -> list[str]:
        """Every opponent's player ID in one env's room, in seat order."""
        return list(self._rooms[env_index].opponent_ids)

    def teammate_id(self, env_index: int) -> str | None:
        """The agent's teammate's player ID in one env's room, or None without
        a teammate."""
        return self._rooms[env_index].teammate_id

    def episode_stats(self, env_index: int) -> dict[str, int]:
        """One env's current episode so far (`EpisodeScorer.episode_stats`)."""
        return self._scorers[env_index].episode_stats()

    def held_controls(self, env_index: int) -> Controls:
        """The controls the agent holds in one env's room
        (`GameAdapter.controls_in_effect`)."""
        return self._rooms[env_index].previous_controls

    def sim_time_ms(self, env_index: int) -> int:
        """The sim time of one env's room, in milliseconds."""
        return self._rooms[env_index].sim_time_ms

    # ------------------------------------------------------------------
    # Rooms
    # ------------------------------------------------------------------

    def _create_room(self, env_index: int, episode: int = 0) -> _Room:
        """Create one stepped room and join the opponent players to it.

        Its creator is the agent, or the first opponent in a game that brings its
        learner.

        With scenarios the room takes the deck's next card; otherwise it plays
        the run's room settings. Its seed and first episode are the env's
        episode count.

        With a teammate the room has teams: its creator is on team 1, and the
        three players join on `JOIN_TEAMS`. Which of them the agent is, and so
        who its teammate and its opponents are, is drawn at each reset.

        Where the match needs it, the dead stay dead (`Match.dead_stay_dead`).

        Raises:
            SteppedEnvError: If a request fails, or the server would respawn the
                dead in a free-for-all or a room with teams
        """
        creator = (
            self.player_name if self._brings_learner is None else self.opponent_name
        )
        stay_dead = {"disableRespawn": True} if self._match.dead_stay_dead else {}
        teams = {"teams": True} if self.teammate is not None else {}
        scenario = self._next_scenario(env_index, episode)
        created = self._setup_request(
            "/api/createGame",
            {
                **stay_dead,
                **teams,
                "playerName": f"{creator}_{env_index}",
                "roomName": f"{self.room_name_prefix}_{self._session}_{env_index}",
                "mapType": scenario.map_type,
                "trainingMode": True,
                "disableRespawnTimer": self.disable_respawn_timer,
                "stepped": True,
                "seed": derive_seed(self.run_seed, env_index, episode),
            },
            refused_hint=TEAMS_REFUSED_HINT if teams else None,
        )
        game = CreateGameResponse.model_validate(created)
        room = _Room(
            room_id=game.room_id,
            room_code=game.room_code,
            room_password=game.room_password,
            agent_id=game.player_id,
            agent_token=game.player_token,
            canvas_size_x=game.canvas_size_x,
            canvas_size_y=game.canvas_size_y,
            scenario=scenario,
            first_episode=episode,
            player_ids=[game.player_id],
            episode=episode,
        )
        self._created_rooms.append(room)
        if stay_dead and not game.disable_respawn:
            raise SteppedEnvError(
                f"Room {room.room_id} does not confirm disableRespawn, which a "
                "room of several opponents needs: the game server predates it; "
                "rebuild it from this checkout"
            )
        if teams:
            room.teams[room.agent_id] = 1
        # The creator already has the first seat if the agent is not a player
        for seat in range(0 if self._brings_learner is None else 1, len(self._others)):
            suffix = f"_{seat}" if seat else ""
            team = {"team": JOIN_TEAMS[seat]} if teams else {}
            joined = self._setup_request(
                "/api/joinGame",
                {
                    "playerName": f"{self.opponent_name}_{env_index}{suffix}",
                    "roomCode": room.room_code,
                    "roomPassword": room.room_password,
                    **team,
                },
            )
            player_id = JoinGameResponse.model_validate(joined).player_id
            room.player_ids.append(player_id)
            if teams:
                room.teams[player_id] = team["team"]
        if self._brings_learner is not None:
            room.agent_id, room.opponent_ids = "", list(room.player_ids)
            return room
        # Until a reset draws the seats the agent is the creator, and with teams
        # its teammate is the player who joined team 1.
        for player_id in room.player_ids[1:]:
            if room.teams.get(player_id) == 1:
                room.teammate_id = player_id
            else:
                room.opponent_ids.append(player_id)
        return room

    def _room_scenario(self, env_index: int, episode: int) -> Scenario | None:
        """The scenario an env's episode plays from room_scenarios, or None
        without them."""
        if self.room_scenarios is None:
            return None
        scenarios = self.room_scenarios[env_index]
        return scenarios[min(episode, len(scenarios) - 1)]

    def _next_scenario(self, env_index: int, episode: int) -> Scenario:
        """What an env's new room plays: its scenario for the episode with
        room_scenarios, the deck's next card with scenarios, else its map of
        the run's room settings."""
        scenario = self._room_scenario(env_index, episode)
        if scenario is not None:
            return scenario
        if self._deck is not None:
            return self._deck.deal()
        return Scenario(self.room_settings.map_for(env_index))

    def map_types(self) -> list[str]:
        """The server's maps of the game that the env plays, as `mapType` names
        them, from `GET /api/maps`. Creates no room.

        Raises:
            SteppedEnvError: If the maps cannot be read
        """
        return [
            info.type for info in self._get_maps().maps if info.game == self.game.name
        ]

    def _build_deck(self, scenarios: ScenarioSpec) -> ScenarioDeck:
        """The deck of the scenarios allowed on the server's maps, in an order
        that derives from the run seed.

        Raises:
            SteppedEnvError: If the maps cannot be read, or a map of the
                scenarios is not on the server
        """
        maps = self.map_types()
        try:
            return ScenarioDeck(build_scenarios(scenarios, maps), self.run_seed)
        except ValueError as e:
            raise SteppedEnvError(str(e)) from e

    def _get_maps(self) -> GetMapsResponse:
        """`GET /api/maps`, retried on a transport error, since a read is
        idempotent.

        Raises:
            SteppedEnvError: On an error response or `setup_retries` failures
        """
        last_error: httpx.HTTPError | None = None
        for attempt in range(self.setup_retries):
            try:
                response = self._client.get(MAPS_ENDPOINT)
            except httpx.TransportError as e:
                last_error = e
                logger.warning(
                    "%s failed (attempt %d of %d): %s",
                    MAPS_ENDPOINT,
                    attempt + 1,
                    self.setup_retries,
                    e,
                )
                if attempt + 1 < self.setup_retries:
                    time.sleep(SETUP_RETRY_BACKOFF_SEC * 2**attempt)
                continue
            data = self._json(response, MAPS_ENDPOINT)
            if response.status_code != 200:
                raise SteppedEnvError(
                    f"{MAPS_ENDPOINT} failed with HTTP {response.status_code}: "
                    f"{data.get('error') or response.text}"
                )
            try:
                return GetMapsResponse.model_validate(data)
            except ValidationError as e:
                raise SteppedEnvError(
                    f"{MAPS_ENDPOINT} returned maps that are not valid: {e}"
                ) from e
        raise SteppedEnvError(
            f"{MAPS_ENDPOINT} failed after {self.setup_retries} attempts: {last_error}"
        )

    def _scenario_due(self, env_index: int) -> bool:
        """Whether an env's room has played its scenario's episodes and takes a
        new card before its next episode; with room_scenarios, whether its next
        episode's scenario differs from its room's."""
        room = self._rooms[env_index]
        listed = self._room_scenario(env_index, room.episode)
        if listed is not None:
            return listed != room.scenario
        return (
            self._deck is not None
            and room.episode - room.first_episode >= self.scenario_episodes
        )

    def _recreate_rooms(self, indices: list[int]) -> None:
        """Close the given envs' rooms and create each again with the deck's
        next card, continuing its episode count.

        Closing is best effort, as in `close()`: a failure logs a warning for
        each room, which the server removes after some idle minutes. A failed
        create stops the run.

        Raises:
            SteppedEnvError: If a create or join fails
        """
        if not indices:
            return
        old = [self._rooms[i] for i in indices]
        self._close_rooms(old)
        for room in old:
            self._created_rooms.remove(room)
        for i, room in zip(indices, old, strict=True):
            self._rooms[i] = self._create_room(i, room.episode)

    def _close_rooms(self, rooms: list[_Room]) -> None:
        """Ask the server to remove the rooms; log a failure for each room."""
        body = {
            "ticksPerStep": self.ticks_per_step,
            "rooms": [
                {"roomId": r.room_id, "playerToken": r.agent_token, "close": True}
                for r in rooms
            ],
        }
        try:
            response = self._client.post(
                STEP_ENDPOINT, json=body, timeout=CLOSE_TIMEOUT_SEC
            )
            response.raise_for_status()
        except httpx.HTTPError as e:
            for room in rooms:
                logger.warning("Could not close stepped room %s: %s", room.room_id, e)

    def _setup_request(
        self,
        endpoint: str,
        body: dict[str, Any],
        refused_hint: str | None = None,
    ) -> dict[str, Any]:
        """POST a room setup request, retrying it only if it was never sent.

        A request that failed with one of `UNSENT_REQUEST_ERRORS` is retried,
        with backoff, up to `setup_retries` attempts; any other transport error
        raises at once (see the module docstring for why). An HTTP 400 answer's
        error quotes the server's message, followed by `refused_hint` if given.

        Raises:
            TrainingStepAPIDisabledError: If the server lacks stepped rooms
            SteppedEnvError: On an error response, a transport error that may
                follow a handled request, or `setup_retries` unsent attempts
        """
        last_error: httpx.HTTPError | None = None
        for attempt in range(self.setup_retries):
            try:
                response = self._client.post(endpoint, json=body)
            except UNSENT_REQUEST_ERRORS as e:
                last_error = e
                logger.warning(
                    "%s failed (attempt %d of %d): %s",
                    endpoint,
                    attempt + 1,
                    self.setup_retries,
                    e,
                )
                if attempt + 1 < self.setup_retries:
                    time.sleep(SETUP_RETRY_BACKOFF_SEC * 2**attempt)
                continue
            except httpx.HTTPError as e:
                raise SteppedEnvError(
                    f"{endpoint} failed with {type(e).__name__}: {e}. The server "
                    "may have handled the request, so it is not retried"
                ) from e
            data = self._json(response, endpoint)
            if response.status_code != 200 or data.get("success") is not True:
                error = str(data.get("error") or response.text)
                if TRAINING_STEP_API_FLAG in error:
                    raise TrainingStepAPIDisabledError(f"{endpoint}: {error}")
                hint = (
                    f". {refused_hint}"
                    if refused_hint and response.status_code == 400
                    else ""
                )
                raise SteppedEnvError(
                    f"{endpoint} failed with HTTP {response.status_code}: {error}{hint}"
                )
            return data
        raise SteppedEnvError(
            f"{endpoint} failed after {self.setup_retries} attempts: {last_error}"
        )

    def _reset_rooms(self, indices: list[int]) -> None:
        """Reset the given rooms, and the opponents for them, in one request."""
        entries: list[dict[str, Any]] = []
        for i in indices:
            room = self._rooms[i]
            seed = derive_seed(self.run_seed, i, room.episode)
            if len(self.opponents) > 1 and self._brings_learner is None:
                self._draw_seat(room, seed)
            entries.append(
                {
                    "roomId": room.room_id,
                    "playerToken": room.agent_token,
                    "reset": True,
                    "seed": seed,
                }
            )
        results = self._post_step(entries)
        for i, result in zip(indices, results, strict=True):
            room = self._rooms[i]
            # A reset does not advance or rewind the room's clock.
            room.sim_time_ms = self._sim_time(result)
            room.state = self._parse_state(room, result, reset=True)
            self._draw_learner(i, room)
            self._check_teams(room, room.state)
            room.episode += 1
            room.episode_steps = 0
            room.episode_return = 0.0
            room.previous_controls = self.game.no_controls()
            room.chosen_controls = self.game.no_controls()
            self._scorers[i].reset(room.state, self._player_stats(result), room.seats)
        for opponent in self._others:
            opponent.reset(indices)

    def _draw_learner(self, env_index: int, room: _Room) -> None:
        """Draw which actor of a room that was just reset learns, in a game that brings
        its learner. The draw is over the actors that the reset reported, in the order
        of their IDs, which are the same in every room of a map.

        Raises:
            SteppedEnvError: If the room has no actor that can learn
        """
        if self._brings_learner is None:
            return
        seed = derive_seed(self.run_seed, env_index, room.episode)
        try:
            room.agent_id = self._brings_learner.draw_learner(
                room.state, np.random.default_rng([seed, _SEAT_STREAM])
            )
        except ValueError as e:
            raise SteppedEnvError(f"Room {room.room_id} has no learner: {e}") from e

    @staticmethod
    def _draw_seat(room: _Room, seed: int) -> None:
        """Draw which of the room's players the agent is, for a room of several
        opponents.

        Players are placed in the order they joined. On a map with fewer spawn
        locations than players the last ones start on top of another player and
        die first more often, so an agent that always joined first would have
        an easier game than its opponents. Any player's token steps the room.

        The draw is over the join order, not the IDs, which the server makes at
        random, so a seed gives the same seats in every run. In a room with
        teams the agent is any of the four players, equally likely, its teammate
        the other player of its team and its opponents those of the other team,
        so neither team nor any seat has an easier spawn.
        """
        rng = np.random.default_rng([seed, _SEAT_STREAM])
        order = rng.permutation(len(room.player_ids))
        drawn = [room.player_ids[i] for i in order]
        if not room.teams:
            room.agent_id, *room.opponent_ids = drawn
            return
        agent, *others = drawn
        team = room.teams[agent]
        room.agent_id = agent
        room.teammate_id = next(p for p in others if room.teams[p] == team)
        room.opponent_ids = [p for p in others if room.teams[p] != team]

    def _check_teams(self, room: _Room, state: State) -> None:
        """Raise if a room with teams does not have every player on the team the
        env joined it to.

        Raises:
            SteppedEnvError: Naming the room, the player and both teams
        """
        for player_id, team in room.teams.items():
            reported = self.game.team(state, player_id)
            if reported != team:
                raise SteppedEnvError(
                    f"Room {room.room_id} reported player {player_id} on team "
                    f"{reported}, which the env joined to team {team}: someone "
                    "else may have joined or moved players in the room"
                )

    def _post_step(self, entries: list[dict[str, Any]]) -> list[dict[str, Any]]:
        """Send one training step request, exactly once, and check its rooms.

        Returns:
            The response's room entries, in request order

        Raises:
            TrainingStepAPIDisabledError: If the endpoint does not exist
            RoomStepError: If any room entry carries an error code
            SteppedEnvError: On a transport failure or a non-200 response
        """
        body = {"ticksPerStep": self.ticks_per_step, "rooms": entries}
        try:
            response = self._client.post(STEP_ENDPOINT, json=body)
        except httpx.HTTPError as e:
            raise SteppedEnvError(f"Training step request failed: {e}") from e
        if response.status_code == 404:
            raise TrainingStepAPIDisabledError(f"{STEP_ENDPOINT} returned HTTP 404")
        data = self._json(response, STEP_ENDPOINT)
        if response.status_code != 200 or data.get("success") is not True:
            error = data.get("error") or response.text
            raise SteppedEnvError(
                f"Training step failed with HTTP {response.status_code}: {error}"
            )
        rooms = data.get("rooms")
        if not isinstance(rooms, list) or len(rooms) != len(entries):
            raise SteppedEnvError(
                f"Training step response holds {len(rooms or [])} rooms, "
                f"expected {len(entries)}"
            )
        for entry, result in zip(entries, rooms, strict=True):
            if result.get("errorCode"):
                raise RoomStepError(
                    str(result.get("roomId") or entry["roomId"]),
                    str(result["errorCode"]),
                    str(result.get("error", "")),
                )
        return rooms

    @staticmethod
    def _json(response: httpx.Response, endpoint: str) -> dict[str, Any]:
        try:
            data = response.json()
        except ValueError as e:
            raise SteppedEnvError(
                f"{endpoint} returned HTTP {response.status_code} with a body that "
                f"is not JSON: {response.text[:200]!r}"
            ) from e
        if not isinstance(data, dict):
            raise SteppedEnvError(f"{endpoint} returned a JSON {type(data).__name__}")
        return data

    @staticmethod
    def _sim_time(result: dict[str, Any]) -> int:
        sim_time = result.get("simTimeMs")
        if not isinstance(sim_time, int):
            raise SteppedEnvError(
                f"Room {result.get('roomId')} returned no simTimeMs: {sim_time!r}"
            )
        return sim_time

    # ------------------------------------------------------------------
    # State, reward and observation
    # ------------------------------------------------------------------

    def _parse_state(
        self, room: _Room, result: dict[str, Any], *, reset: bool = False
    ) -> State:
        """Build a room's state from a step result.

        Raises:
            SteppedEnvError: If the agent, an opponent or the teammate has no
                state, or the result holds a player the env did not join, or an actor
                that the room did not have at its first reset
        """
        objects = result.get("objectStates") or {}
        players = self.game.player_ids(objects)
        if self._brings_learner is not None:
            self._check_other_actors(room, self._brings_learner, result)
            players += room.other_actor_ids or []
        self._check_no_unknown_players(room, [*players, *self._reported_stats(result)])
        agent = () if room.agent_id == "" else ((room.agent_id, "agent"),)
        for player_id, role in (
            *agent,
            *((opponent_id, "opponent") for opponent_id in room.opponent_ids),
            *(() if room.teammate_id is None else ((room.teammate_id, "teammate"),)),
        ):
            if player_id not in players:
                raise SteppedEnvError(
                    f"Room {room.room_id} returned no state for its {role} {player_id}"
                )
        return self.game.parse_state(
            objects,
            room.player_ids,
            None if reset else room.state,
            (room.canvas_size_x, room.canvas_size_y),
        )

    def _check_other_actors(
        self, room: _Room, game: DrawsLearner, result: dict[str, Any]
    ) -> None:
        """Take the actors that are not players from a room's first result, and raise if
        a later one has others: the learner is one of them, and the state and the
        statistics of each are read by its ID.

        Raises:
            SteppedEnvError: Naming the room and the actor
        """
        reported = game.other_actor_ids(result.get("objectStates") or {})
        if room.other_actor_ids is None:
            room.other_actor_ids = reported
        for actor_id in reported:
            if actor_id not in room.other_actor_ids:
                raise SteppedEnvError(
                    f"Room {room.room_id} reported {actor_id}, which it did not have "
                    "at its first reset"
                )
        stats = self._reported_stats(result)
        for actor_id in room.other_actor_ids:
            what = "learner" if actor_id == room.agent_id else "actor"
            for part, holds in (
                ("state", actor_id in reported),
                ("stats", actor_id in stats),
            ):
                if not holds:
                    raise SteppedEnvError(
                        f"Room {room.room_id} returned no {part} for its {what} "
                        f"{actor_id}"
                    )

    @staticmethod
    def _check_no_unknown_players(room: _Room, reported: list[str]) -> None:
        """Raise if a room's result holds a player the env did not join.

        Such a player (a second opponent joined by a retry whose first answer
        was lost, for example) plays in the room but is not observed, and its
        deaths in the player stats would count towards the opponent deaths that
        end an episode.

        Raises:
            SteppedEnvError: Naming the room and the unknown player
        """
        for player_id in reported:
            if player_id not in (*room.player_ids, *(room.other_actor_ids or ())):
                raise SteppedEnvError(
                    f"Room {room.room_id} reported player {player_id}, which the "
                    "env did not join"
                )

    @staticmethod
    def _reported_stats(result: dict[str, Any]) -> dict[str, Any]:
        """The stats of a result by player ID, unchecked."""
        return result.get("playerStats") or {}

    @staticmethod
    def _state(room: _Room) -> State:
        if room.state is None:
            raise RuntimeError(f"Room {room.room_id} has no state; call reset first")
        return room.state

    def _player_stats(self, result: dict[str, Any]) -> Stats:
        """A room's stats by player ID.

        Raises:
            SteppedEnvError: If an entry lacks one of the game's `required_stats`.
                Reading them as 0 would record stomps as arrow kills, and the
                agent's actions as none
        """
        stats = self._reported_stats(result)
        for entry in stats.values():
            missing = [name for name in self.game.required_stats if name not in entry]
            if missing:
                raise SteppedEnvError(
                    f"Room {result.get('roomId')} returned player stats without "
                    f"{', '.join(missing)}: the game server predates them; "
                    "rebuild it from this checkout"
                )
        return stats

    def _observe(self, room: _Room) -> NDArray[np.float32]:
        """The agent's observation of the room."""
        return self._observer.build(
            self._state(room),
            room.agent_id,
            now_ms=float(room.sim_time_ms),
            previous_controls=room.chosen_controls,
        )
