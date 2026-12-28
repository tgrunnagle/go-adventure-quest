"""The archery's `GameAdapter`, and how it scores an episode."""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from typing import TYPE_CHECKING, Any

from bot.adapter import Seats, Stats, StepScore
from bot.game.controls import (
    CONTROL_DIMS,
    Controls,
    controls_after_death,
    controls_in_effect,
    map_controls,
)
from bot.game.observation.egocentric import (
    EgocentricObservationBuilder,
    EgocentricObservationConfig,
)
from bot.game.reward import RewardConfig, StandardRewardFunction
from bot.game.self_landing import SelfLandingTracker
from bot.game.termination import TerminationConfig, TerminationTracker
from bot.models import (
    ArrowState,
    BlockState,
    GameState,
    PlayerState,
    PlayerStatsDTO,
)

if TYPE_CHECKING:
    from bot.bots.base_bot import BotAction

REQUIRED_PLAYER_STATS: tuple[str, ...] = (
    "stompKills",
    "catches",
    "arrowsShot",
    "dashes",
    "arrowPickups",
)
"""Player stats every training step must report: the stomp kills behind an episode's
cause, and the agent's action counts."""


def bot_action_to_json(action: BotAction) -> dict[str, Any]:
    """The step API's JSON form of one control-mapping event."""
    match action:
        case ("mouse_left" | "mouse_right" as button, is_down, x, y):
            return {
                "type": "click",
                "isDown": bool(is_down),
                "x": float(x),
                "y": float(y),
                "button": 2 if button == "mouse_right" else 0,
            }
        case ("direction", radians):
            return {"type": "direction", "direction": float(radians)}
        case (key, is_down):
            return {"type": "key", "key": str(key).upper(), "isDown": bool(is_down)}
    raise ValueError(f"Unknown bot action: {action!r}")


class Archery:
    """The archery as a `GameAdapter`."""

    name = "archery"
    action_dims = CONTROL_DIMS
    required_stats = REQUIRED_PLAYER_STATS

    @property
    def observation_size(self) -> int:
        return EgocentricObservationConfig().total_size

    def new_observer(
        self, config: EgocentricObservationConfig | None = None
    ) -> EgocentricObservationBuilder:
        return EgocentricObservationBuilder(config)

    def new_match(
        self,
        reward_config: RewardConfig | None,
        termination_config: TerminationConfig | None,
        *,
        opponents: int,
        teammate: bool,
        max_episode_steps: int,
    ) -> ArcheryMatch:
        """The match the configs describe. Without a termination_config several
        opponents play last one standing, and one a single life.

        Raises:
            ValueError: If a last_standing termination_config does not wait for every
                opponent's death, whole_team is given without a teammate, or a
                kill-target one with a teammate
        """
        if termination_config is None:
            termination_config = (
                TerminationConfig.last_one_standing(opponents, max_episode_steps)
                if opponents > 1
                else TerminationConfig(max_timesteps=max_episode_steps)
            )
        elif (
            termination_config.last_standing
            and termination_config.max_opponent_deaths != opponents
        ):
            raise ValueError(
                f"last_standing needs max_opponent_deaths {opponents}, the "
                f"number of opponents, got {termination_config.max_opponent_deaths}"
            )
        if termination_config.whole_team and not teammate:
            raise ValueError("whole_team needs a teammate")
        if termination_config.any_player and teammate:
            raise ValueError("A kill-target match has no teams: give no teammate")
        return ArcheryMatch(reward_config, termination_config, opponents)

    def player_ids(self, objects: Mapping[str, Any]) -> list[str]:
        return [
            object_id
            for object_id, state in objects.items()
            if state is not None
            and state.get("objectType") == GameState.OBJECT_TYPE_PLAYER
        ]

    def parse_state(
        self,
        objects: Mapping[str, Any],
        player_ids: Sequence[str],
        previous: GameState | None,
        canvas_size: tuple[int, int],
    ) -> GameState:
        """The players are listed in join order: the result sorts them by their
        random IDs, which would decide the order of two at the same distance in an
        observation, so a seed would not repeat."""
        blocks: dict[str, BlockState] = {}
        arrows: dict[str, ArrowState] = {}
        for object_id, state in objects.items():
            if state is None:
                continue
            object_type = state.get("objectType")
            if object_type == GameState.OBJECT_TYPE_ARROW:
                arrows[object_id] = ArrowState.model_validate(state)
            elif object_type == GameState.OBJECT_TYPE_BLOCK:
                blocks[object_id] = BlockState.model_validate(state)
        if previous is not None:
            blocks = {**previous.blocks, **blocks} if blocks else previous.blocks
        return GameState(
            players={p: PlayerState.model_validate(objects[p]) for p in player_ids},
            arrows=arrows,
            blocks=blocks,
            canvas_size_x=canvas_size[0],
            canvas_size_y=canvas_size[1],
        )

    def team(self, state: GameState, player_id: str) -> int | None:
        return state.players[player_id].team

    def no_controls(self) -> Controls:
        return Controls()

    def controls_from_action(self, action: Sequence[int]) -> Controls:
        return Controls.from_action(action)

    def map_controls(
        self,
        previous: Controls,
        wanted: Controls,
        state: GameState,
        player_id: str,
        now_ms: float,
    ) -> list[BotAction]:
        return map_controls(
            previous,
            wanted,
            state.players[player_id],
            state.canvas_size_x,
            state.canvas_size_y,
            now_ms,
        )

    def controls_in_effect(
        self, wanted: Controls, state: GameState, player_id: str
    ) -> Controls:
        return controls_in_effect(wanted, state.players[player_id])

    def controls_after_death(self, in_effect: Controls) -> Controls:
        return controls_after_death(in_effect)

    def event_to_json(self, event: BotAction) -> dict[str, Any]:
        return bot_action_to_json(event)


class ArcheryMatch:
    """The reward and termination of an environment's rooms."""

    def __init__(
        self,
        reward_config: RewardConfig | None,
        termination_config: TerminationConfig,
        opponents: int,
    ) -> None:
        self.reward_config = reward_config
        self.termination_config = termination_config
        self._opponents = opponents

    @property
    def dead_stay_dead(self) -> bool:
        """With several opponents, unless the rooms play to a kill target: one
        opponent dying twice would count as two dead opponents."""
        return self._opponents > 1 and not self.termination_config.any_player

    def new_scorer(self) -> ArcheryScorer:
        return ArcheryScorer(self.reward_config, self.termination_config)


class ArcheryScorer:
    """Scores one room's episodes from the player stats and states of its steps."""

    def __init__(
        self,
        reward_config: RewardConfig | None,
        termination_config: TerminationConfig,
    ) -> None:
        self._termination_config = termination_config
        self._win_reward = reward_config.win_reward if reward_config else 0.0
        self._teammate_kill_reward = (
            reward_config.teammate_kill_reward if reward_config else 0.0
        )
        self._reward_fn = StandardRewardFunction(reward_config)
        # None when a self-landing costs nothing
        self._self_landing = (
            SelfLandingTracker(reward_config.self_landing_radius_px)
            if reward_config and reward_config.self_landing_penalty
            else None
        )
        self._tracker = TerminationTracker(termination_config)
        self._seats = Seats("", ())
        # Each player's deaths in the episode as last reported
        self.deaths: dict[str, int] = {}
        self._opponent_deaths = 0
        self._opponent_kills = 0
        self._opponent_stomp_kills = 0
        self._teammate_kills = 0
        # The agent's counts as last reported. A reset clears them on the server, so
        # they are the current episode's.
        self._agent_stats: PlayerStatsDTO | None = None

    def reset(self, state: GameState, stats: Stats, seats: Seats) -> None:
        self._seats = seats
        self.deaths = {}
        self._opponent_deaths = 0
        self._opponent_kills = 0
        self._opponent_stomp_kills = 0
        self._teammate_kills = 0
        self._agent_stats = self._reported_agent_stats(stats)
        self._reward_fn.reset(self._agent_stats, self._arrows_held(state))
        if self._self_landing is not None:
            self._self_landing.reset(state, stats)
        self._tracker.reset()

    def _reported_agent_stats(self, stats: Stats) -> PlayerStatsDTO | None:
        entry = stats.get(self._seats.agent_id)
        if entry is None:
            return None
        return PlayerStatsDTO.model_validate(
            {
                "kills": 0,
                "deaths": 0,
                **entry,
                "playerId": self._seats.agent_id,
                "playerName": "",
            }
        )

    def _arrows_held(self, state: GameState) -> int | None:
        """The arrows the agent holds, or None while it is dead."""
        agent = state.players[self._seats.agent_id]
        return None if agent.dead else agent.arrow_count

    def score(self, state: GameState, stats: Stats) -> StepScore:
        """Reward and termination for one step.

        In a room with teams:

        - The opponents are the other team; the teammate is not one of them.
        - The teammate's death ends nothing by itself. With `whole_team`, the
          episode ends once both the agent and its teammate are dead.
        - Only the opponents' kills and stomps decide what killed the agent, never
          the teammate's.
        - Each kill of the teammate, by arrow or stomp, earns
          `teammate_kill_reward`. It is not the agent's kill.
        - The dead stay dead, so no step counts more kills than there are
          opponents, and the teammate's kills need no cap.
        """
        seats = self._seats
        previous = self._reward_fn.get_episode_stats()
        reported = self._reported_agent_stats(stats)
        current = self._credited_stats(reported, previous)
        self_landings = 0
        if self._self_landing is not None:
            self_landings = self._self_landing.update(
                state, stats, seats.agent_id, list(seats.opponent_ids)
            )
        reward = self._reward_fn.calculate(
            current, self._arrows_held(state), self_landings
        )

        tracker = self._tracker
        tracker.increment_timestep()
        if seats.teammate_id is not None:
            teammate = stats.get(seats.teammate_id, {})
            teammate_kills = int(teammate.get("kills", 0))
            new_teammate_kills = teammate_kills - self._teammate_kills
            reward += new_teammate_kills * self._teammate_kill_reward
            self._teammate_kills = teammate_kills
            tracker.update_teammate(int(teammate.get("deaths", 0)) > 0)
        opponents = [
            s
            for player_id, s in stats.items()
            if player_id not in (seats.agent_id, seats.teammate_id)
        ]
        opponent_deaths = sum(int(entry.get("deaths", 0)) for entry in opponents)
        opponent_kills = sum(int(entry.get("kills", 0)) for entry in opponents)
        opponent_stomp_kills = sum(int(entry["stompKills"]) for entry in opponents)
        tracker.update_opponent_kills(
            [int(entry.get("kills", 0)) for entry in opponents]
        )
        stomp_kills_before = self._agent_stats.stomp_kills if self._agent_stats else 0
        if current is not None:
            tracker.update_from_stats(
                current_kills=current.kills,
                current_deaths=current.deaths,
                prev_kills=previous["prev_kills"],
                prev_deaths=previous["prev_deaths"],
                current_opponent_deaths=opponent_deaths,
                prev_opponent_deaths=self._opponent_deaths,
                new_stomp_kills=current.stomp_kills - stomp_kills_before,
                # With one opponent, whom it lands on is the agent. With several
                # this can miscount a step in which one lands on another while
                # the agent dies by an arrow.
                new_stomp_deaths=opponent_stomp_kills - self._opponent_stomp_kills,
                # A death no opponent is credited with is cause other.
                # With several opponents, one killing another in the step the agent
                # dies so makes it an arrow.
                new_opponent_kills=opponent_kills - self._opponent_kills,
            )
            self._agent_stats = reported
        self._opponent_deaths = opponent_deaths
        self._opponent_kills = opponent_kills
        self._opponent_stomp_kills = opponent_stomp_kills
        terminated, truncated = tracker.check_termination(is_game_over=False)
        reason = tracker.get_termination_reason(terminated, truncated)
        # A kill-target match can be won at the step limit too. It stays truncated,
        # so the learner also bootstraps from its last observation.
        ended = terminated or (truncated and self._termination_config.any_player)
        if ended and tracker.outcome == "win":
            reward += self._win_reward
        return StepScore(reward, terminated, truncated, reason, self._new_deaths(stats))

    def _new_deaths(self, stats: Stats) -> frozenset[str]:
        """The players whose deaths grew since the last step."""
        deaths = {p: int(entry.get("deaths", 0)) for p, entry in stats.items()}
        died = {p for p, count in deaths.items() if count > self.deaths.get(p, 0)}
        self.deaths = deaths
        return frozenset(died)

    def _credited_stats(
        self, current: PlayerStatsDTO | None, previous: dict[str, int]
    ) -> PlayerStatsDTO | None:
        """The agent's stats with only the kills and deaths the episode can hold.

        One step spans several ticks, and the rooms respawn a killed player
        within the tick, so the step that ends an episode can report more
        kills or deaths than the termination thresholds allow: a one-life
        episode's last step could count an opponent killed, respawned and
        killed again. Kills past max_opponent_deaths (or target_kills) and
        deaths past max_deaths happen after the episode ended; they earn no
        reward and are not counted.

        The agent's other counts, its pickups among them, are left as reported:
        the stats do not say whether one came before or after the death in the
        same step, so a cap would also drop pickups the episode does hold.
        At most the last step's pickups are credited that way.
        """
        if current is None:
            return None
        config = self._termination_config
        tracker = self._tracker
        kills = current.kills - previous["prev_kills"]
        deaths = current.deaths - previous["prev_deaths"]
        kill_caps = [
            cap
            for cap in (config.max_opponent_deaths, config.target_kills)
            if cap is not None
        ]
        if kill_caps:
            kills = min(kills, max(0, min(kill_caps) - tracker.episode_kills))
        if config.max_deaths is not None:
            deaths = min(deaths, max(0, config.max_deaths - tracker.episode_deaths))
        return current.model_copy(
            update={
                "kills": previous["prev_kills"] + kills,
                "deaths": previous["prev_deaths"] + deaths,
            }
        )

    def episode_stats(self) -> dict[str, int]:
        """Timesteps, deaths, kills, opponent deaths."""
        return self._tracker.get_episode_stats()

    def episode_info(self) -> dict[str, Any]:
        tracker, stats = self._tracker, self._agent_stats
        return {
            "kills": tracker.episode_kills,
            "deaths": tracker.episode_deaths,
            "outcome": tracker.outcome,
            "cause": tracker.episode_cause,
            "trade": tracker.episode_trade,
            "catches": stats.catches if stats else 0,
            "shots": stats.arrows_shot if stats else 0,
            "dashes": stats.dashes if stats else 0,
            "arrow_pickups": stats.arrow_pickups if stats else 0,
        }
