"""The toy game: the smallest game whose learner is a player with opponents.

It shares nothing with a shipped game, so what is tested with it is the training
framework's own. Two or more players stand on a line and see how far the nearest other
one is. A control walks left or right, another hops, which a player cannot do again
before its `ready` time. A player that dies can lose the episode, as `ToyEnd` says.

`FakeTrainingServer` runs its rooms. In every unit test, configs, models and the registry
know it as `game: toy` (see `conftest.py`).
"""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any, NamedTuple

import numpy as np
from gymnasium import spaces

from bot.adapter import Seats, Stats, StepScore

TOY = "toy"
WALKER, TREE = "walker", "tree"
SIGHT = 100.0
"""How far a player sees another one, in units of the line."""

MAX_WAIT_MS = 1000.0
MOVES = {-1: "left", 0: "stop", 1: "right"}
"""The event that starts each move."""

LEFT: dict[str, Any] = {"type": "direction", "direction": -1.0}
STOP: dict[str, Any] = {"type": "direction", "direction": 0.0}
RIGHT: dict[str, Any] = {"type": "direction", "direction": 1.0}
HOPS: dict[str, Any] = {"type": "key", "key": "W", "isDown": True}
EVENTS = {"left": LEFT, "stop": STOP, "right": RIGHT, "hop": HOPS}
"""The events as the server takes them."""

ACTION_DIMS = (3, 2)
IDLE, WALK_LEFT, WALK_RIGHT, HOP = (1, 0), (0, 0), (2, 0), (1, 1)
"""Actions of the policy. Unlike in most games, the zeros of an action are a move."""


class ToyControls(NamedTuple):
    """A direction of -1 to 1, and whether to hop."""

    move: int = 0
    hop: bool = False


@dataclass(frozen=True)
class Walker:
    """A player.

    Attributes:
        position: Where it is on the line
        ready_ms: The sim time from which it can hop
        held: Whether a wall holds it, which makes the server let go of its move
        dead: Whether it is dead
    """

    position: float
    ready_ms: float = 0.0
    held: bool = False
    dead: bool = False


@dataclass(frozen=True)
class ToyState:
    """The players, in the order they joined, and the map's trees."""

    players: dict[str, Walker]
    trees: tuple[str, ...] = ()


@dataclass(frozen=True)
class ToyReward:
    """What the agent is paid for a kill, its death and each step."""

    kill: float = 1.0
    death: float = -1.0
    step: float = -0.001


@dataclass(frozen=True)
class ToyEnd:
    """When an episode ends besides at the step limit.

    Attributes:
        max_steps: The step limit (that of the environment if None)
        one_life: Whether it ends when the agent, or every opponent, has died
    """

    max_steps: int | None = None
    one_life: bool = True


class ToyScorer:
    """Scores one room's episodes from the players' kills and deaths."""

    def __init__(self, reward: ToyReward, end: ToyEnd, max_steps: int) -> None:
        self.reward, self.end, self.max_steps = reward, end, max_steps

    def reset(self, state: ToyState, stats: Stats, seats: Seats) -> None:
        self.seats = seats
        self.steps = 0
        self.before = self.now = stats
        self.outcome: str | None = None

    def score(self, state: ToyState, stats: Stats) -> StepScore:
        before, self.now = self.now, stats
        agent = self.seats.agent_id
        self.steps += 1
        died = {p for p in stats if stats[p]["deaths"] > before[p]["deaths"]}
        reward = (
            self.reward.step
            + self.reward.kill * (stats[agent]["kills"] - before[agent]["kills"])
            + self.reward.death * (stats[agent]["deaths"] - before[agent]["deaths"])
        )
        reason = None
        if self.end.one_life and stats[agent]["deaths"]:
            self.outcome, reason = "loss", "agent_dead"
        elif self.end.one_life and all(
            stats[p]["deaths"] for p in self.seats.opponent_ids
        ):
            self.outcome, reason = "win", "opponents_dead"
        terminated = reason is not None
        truncated = not terminated and self.steps >= self.max_steps
        if truncated:
            self.outcome, reason = "draw", "max_timesteps"
        return StepScore(reward, terminated, truncated, reason, frozenset(died))

    def episode_stats(self) -> dict[str, int]:
        mine = self.now[self.seats.agent_id]
        return {
            "episode_timesteps": self.steps,
            "episode_kills": mine["kills"],
            "episode_deaths": mine["deaths"],
        }

    def episode_info(self) -> dict[str, Any]:
        mine = self.now[self.seats.agent_id]
        return {
            "kills": mine["kills"],
            "deaths": mine["deaths"],
            "outcome": self.outcome,
        }


class ToyMatch:
    """One opponent respawns, unless its death ends the episode; several stay dead."""

    def __init__(self, reward: ToyReward, end: ToyEnd, max_steps: int, many: bool):
        self._scoring = (reward, end, max_steps)
        self.dead_stay_dead = many

    def new_scorer(self) -> ToyScorer:
        return ToyScorer(*self._scoring)


class ToyObserver:
    """The way to the nearest other player, the move and hop chosen last, and the
    seconds until the player can hop."""

    def observation_space(self) -> spaces.Box:
        low = np.array([-SIGHT, -1, 0, 0], np.float32)
        return spaces.Box(low, np.array([SIGHT, 1, 1, 1], np.float32), dtype=np.float32)

    def build(
        self,
        state: ToyState,
        player_id: str,
        now_ms: float,
        previous_controls: ToyControls | None = None,
    ) -> np.ndarray:
        me = state.players[player_id]
        ways = [
            other.position - me.position
            for i, other in state.players.items()
            if i != player_id and not other.dead
        ]
        way = min(ways, key=abs, default=0.0)
        move, hop = previous_controls or ToyControls()
        wait = min(max(me.ready_ms - now_ms, 0.0), MAX_WAIT_MS) / 1000
        return np.array([np.clip(way, -SIGHT, SIGHT), move, hop, wait], np.float32)


class ToyGame:
    """The toy game as a `GameAdapter`."""

    name = TOY
    action_dims = ACTION_DIMS
    observation_size = 4
    required_stats = ("kills", "deaths")

    def new_observer(self, config: Any | None = None) -> ToyObserver:
        return ToyObserver()

    def new_match(
        self,
        reward_config: ToyReward | None,
        termination_config: ToyEnd | None,
        *,
        opponents: int,
        max_episode_steps: int,
        **_: Any,
    ) -> ToyMatch:
        end = termination_config or ToyEnd()
        return ToyMatch(
            reward_config or ToyReward(),
            end,
            end.max_steps or max_episode_steps,
            many=opponents > 1,
        )

    def player_ids(self, objects: Mapping[str, Any]) -> list[str]:
        return [i for i, state in objects.items() if state["objectType"] == WALKER]

    def parse_state(
        self,
        objects: Mapping[str, Any],
        player_ids: Sequence[str],
        previous: ToyState | None,
        canvas_size: tuple[int, int],
    ) -> ToyState:
        players = {
            i: Walker(
                objects[i]["position"],
                objects[i].get("ready", 0.0),
                objects[i].get("held", False),
                objects[i].get("dead", False),
            )
            for i in player_ids
        }
        if previous is not None:
            return ToyState(players, previous.trees)
        trees = [i for i, state in objects.items() if state["objectType"] == TREE]
        return ToyState(players, tuple(trees))

    def team(self, state: ToyState, player_id: str) -> int | None:
        return None

    def no_controls(self) -> ToyControls:
        return ToyControls()

    def controls_from_action(self, action: Sequence[int]) -> ToyControls:
        move, hop = (int(a) for a in action)
        if not (0 <= move < 3 and 0 <= hop < 2):
            raise ValueError(f"not an action of the toy game: {action}")
        return ToyControls(move - 1, bool(hop))

    def map_controls(
        self,
        previous: ToyControls,
        wanted: ToyControls,
        state: ToyState,
        player_id: str,
        now_ms: float,
    ) -> list[str]:
        """A move is sent when it changes, and a hop at each decision for one that
        comes when the player is ready."""
        events = [] if wanted.move == previous.move else [MOVES[wanted.move]]
        if wanted.hop and now_ms >= state.players[player_id].ready_ms:
            events.append("hop")
        return events

    def controls_in_effect(
        self, wanted: ToyControls, state: ToyState, player_id: str
    ) -> ToyControls:
        return wanted._replace(move=0) if state.players[player_id].held else wanted

    def controls_after_death(self, in_effect: ToyControls) -> ToyControls:
        return in_effect._replace(move=0)

    def event_to_json(self, event: str) -> dict[str, Any]:
        return EVENTS[event]


def walker_state(
    player_id: str, position: float = 0.0, **fields: Any
) -> dict[str, Any]:
    """A player's state as the server serialises it."""
    return {
        "id": player_id,
        "objectType": WALKER,
        "position": position,
        "dead": False,
        **fields,
    }


def tree_state(tree_id: str, position: float) -> dict[str, Any]:
    """The state of a tree, one of the map's objects, which only a reset reports."""
    return {"id": tree_id, "objectType": TREE, "position": position}


def actions(action: tuple[int, int], num_envs: int = 1) -> np.ndarray:
    """The same action for every env."""
    return np.tile(np.array(action, dtype=np.int64), (num_envs, 1))


def random_position(rng: np.random.Generator) -> float:
    """A position, sometimes too far to be seen from another one."""
    return float(rng.uniform(-3 * SIGHT, 3 * SIGHT))
