"""What the training framework needs from a game.

The environments, opponents, live model bots and the registry play a game only through
a `GameAdapter`: its action space and control mapping, its observation, its state, and
the reward and end of its episodes. `bot.game.game_named` finds the adapter of a game.

A game's learner is a player that joins a room, against opponents like itself, unless its
adapter is a `DrawsLearner`. A tool whose opponents are players like the learner, such as
self-play, asks the adapter (`require_player_learner`), not for a game by its name.

A state, controls, events and the two configs are opaque here: the framework keeps
them and hands them back to the adapter that made them.
"""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any, NamedTuple, Protocol, TypeAlias, runtime_checkable

import numpy as np
from gymnasium import spaces
from numpy.typing import NDArray

State: TypeAlias = Any
"""A room's state, from `GameAdapter.parse_state`."""

Controls: TypeAlias = Any
"""What a player holds, from `GameAdapter.controls_from_action`."""

Event: TypeAlias = Any
"""One input of a player, from `GameAdapter.map_controls` or a scripted opponent."""

Stats: TypeAlias = Mapping[str, Mapping[str, Any]]
"""A room's `playerStats`: the statistics of each player, and of each other actor that the
game keeps some of, since the reset, by its ID."""


@dataclass(frozen=True)
class Seats:
    """Who plays a room's episode, by player ID.

    Attributes:
        agent_id: The player that learns, or in a game that `DrawsLearner` the actor
        opponent_ids: Its opponents
        teammate_id: Its teammate, in a room with teams
    """

    agent_id: str
    opponent_ids: tuple[str, ...]
    teammate_id: str | None = None


class StepScore(NamedTuple):
    """What one server step was worth to the agent.

    Attributes:
        reward: The step's reward
        terminated: Whether the episode ended by the rules
        truncated: Whether it was cut off by the step limit
        reason: Why it ended, or None
        died: The players that died in the step, also those alive again at its end.
            The server has let go of their inputs
    """

    reward: float
    terminated: bool
    truncated: bool
    reason: str | None
    died: frozenset[str]


class EpisodeScorer(Protocol):
    """Scores the episodes of one room, one after another."""

    def reset(self, state: State, stats: Stats, seats: Seats) -> None:
        """Start an episode from what the room's reset returned."""
        ...

    def score(self, state: State, stats: Stats) -> StepScore:
        """Score one server step, from the state and the stats it ended with."""
        ...

    def episode_stats(self) -> dict[str, int]:
        """The current episode's counts so far."""
        ...

    def episode_info(self) -> dict[str, Any]:
        """What `infos[i]["episode"]` holds of the episode besides its return,
        length, time and scenario."""
        ...


class Match(Protocol):
    """The reward and the end of the episodes of an environment's rooms."""

    @property
    def dead_stay_dead(self) -> bool:
        """Whether the rooms must keep the dead dead until the reset."""
        ...

    def new_scorer(self) -> EpisodeScorer:
        """The scorer of one room."""
        ...


class Observer(Protocol):
    """Builds observations. It may cache, so each environment or bot has its own."""

    def observation_space(self) -> spaces.Box: ...

    def build(
        self,
        state: State,
        player_id: str,
        now_ms: float,
        previous_controls: Controls | None = None,
    ) -> NDArray[np.float32]:
        """A player's observation at a sim time, with the controls it chose last."""
        ...


class GameAdapter(Protocol):
    """One game, as the training framework sees it.

    Attributes:
        name: What the server calls the game, in `GET /api/maps`
        action_dims: Choices per control: the policy's action space is
            `MultiDiscrete(action_dims)`
        observation_size: Length of the default observation
        required_stats: Player stats every step result must report
    """

    @property
    def name(self) -> str: ...

    @property
    def action_dims(self) -> tuple[int, ...]: ...

    @property
    def observation_size(self) -> int: ...

    @property
    def required_stats(self) -> tuple[str, ...]: ...

    def new_observer(self, config: Any | None = None) -> Observer:
        """An observation builder, with the default layout if config is None."""
        ...

    def new_match(
        self,
        reward_config: Any | None,
        termination_config: Any | None,
        *,
        opponents: int,
        teammate: bool,
        max_episode_steps: int,
    ) -> Match:
        """The match that an environment's rooms play.

        Args:
            reward_config: The game's reward configuration, or None for its default
            termination_config: The game's rule for the end of an episode, or None
                for the one that fits the players
            opponents: Opponents per room
            teammate: Whether the agent has a teammate
            max_episode_steps: Server steps before an episode is truncated, unless
                termination_config sets its own limit

        Raises:
            ValueError: If termination_config does not fit the players
        """
        ...

    def player_ids(self, objects: Mapping[str, Any]) -> list[str]:
        """The IDs of the players among a step result's `objectStates`."""
        ...

    def parse_state(
        self,
        objects: Mapping[str, Any],
        player_ids: Sequence[str],
        previous: State | None,
        canvas_size: tuple[int, int],
    ) -> State:
        """A room's state from a step result's `objectStates`.

        Args:
            objects: The states by object ID. Only a reset reports the map's objects
            player_ids: The room's players in the order they joined, which the state
                must keep. Each has a state
            previous: The room's state before, which has the map's objects; None on a
                reset
            canvas_size: The room's width and height in pixels
        """
        ...

    def team(self, state: State, player_id: str) -> int | None:
        """The team a player is on in a room with teams."""
        ...

    def no_controls(self) -> Controls:
        """The controls of a player that holds nothing."""
        ...

    def controls_from_action(self, action: Sequence[int]) -> Controls:
        """The controls of one action of the policy.

        Raises:
            ValueError: If the action is not one of `action_dims`
        """
        ...

    def map_controls(
        self,
        previous: Controls,
        wanted: Controls,
        state: State,
        player_id: str,
        now_ms: float,
    ) -> list[Event]:
        """The events that take a player from the controls it holds to the wanted
        ones, in the order to send them."""
        ...

    def controls_in_effect(
        self, wanted: Controls, state: State, player_id: str
    ) -> Controls:
        """The controls the server holds after the events of `map_controls`."""
        ...

    def controls_after_death(self, in_effect: Controls) -> Controls:
        """The controls the server still holds for a player that died."""
        ...

    def event_to_json(self, event: Event) -> dict[str, Any]:
        """An event as an action of the training step API."""
        ...


@runtime_checkable
class DrawsLearner(Protocol):
    """A `GameAdapter` whose learner is not a player that joined, but an actor that the
    map brings, such as an enemy.

    Every player is then an opponent of the learner. The environment draws the learner
    anew at each reset, and sends the learner's inputs with the token of the player who
    created the room, as it sends everybody's.

    Attributes:
        max_decision_ticks: The longest decision interval at which the server still
            follows the learner's inputs, in 20 ms ticks
    """

    @property
    def max_decision_ticks(self) -> int: ...

    def other_actor_ids(self, objects: Mapping[str, Any]) -> list[str]:
        """The IDs of the actors that are not players, among a step result's
        `objectStates`. A room keeps the ones it has at its first reset."""
        ...

    def draw_learner(self, state: State, rng: np.random.Generator) -> str:
        """The ID of the actor that learns in the episode that a reset has begun.

        Raises:
            ValueError: If the room has none that can
        """
        ...


def require_player_learner(game: GameAdapter, what: str) -> None:
    """Refuse a game whose learner is not a player, for a tool that puts models on the
    seats of players.

    Args:
        game: The game
        what: The tool, such as "A curriculum"

    Raises:
        ValueError: Naming the tool and the game, with the reason
    """
    if isinstance(game, DrawsLearner):
        raise ValueError(
            f"{what} needs a game whose learner is a player with opponents like "
            f"itself; in game: {game.name} the learner is an actor that the map brings"
        )
