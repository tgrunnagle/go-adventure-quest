"""Opponents for the stepped environment: who the agent trains against.

An opponent chooses the opponent player's events for every room of a
`SteppedVecEnv` in one step. The environment calls it with the batch of
current game states, each room's opponent player ID and each room's sim time,
and sends the returned events in the same step request as the agent's. When
an env's episode ends, the environment resets the opponent for that env.

One stage ships: `stationary` sends nothing, so the opponent stands where it spawns. A
registry model can be the opponent too (`bot.gym.model_opponent`), alone or drawn from a
pool for each episode (`self_play`, see `bot.training.self_play`).

Usage:
    from bot.gym import SteppedVecEnv
    from bot.gym.opponents import make_opponent

    env = SteppedVecEnv(
        num_envs=8, http_url=url, game=game, opponent=make_opponent("stationary")
    )
"""

from __future__ import annotations

from collections.abc import Sequence
from typing import Literal, Protocol, get_args, runtime_checkable

import numpy as np

from bot.adapter import Event, State

OpponentStage = Literal["stationary"]
"""The opponent the agent trains or is evaluated against."""

OPPONENT_STAGES: tuple[str, ...] = get_args(OpponentStage)

STATIONARY: OpponentStage = "stationary"
"""The stage that sends nothing; also what a `ModelOpponent` chooser names for an
episode its player sits out."""

TrainingOpponent = OpponentStage | Literal["self_play"]
"""What a run's `opponent` setting may name: a stage, or self-play."""

SELF_PLAY = "self_play"
"""Train against the opponent pool: past snapshots, and a player that stands still."""

TRAINING_OPPONENTS: tuple[str, ...] = (*OPPONENT_STAGES, SELF_PLAY)


def unknown_opponent_message(opponent: object) -> str:
    """The error for a training opponent that is neither a stage nor self-play."""
    return (
        f"Unknown opponent {opponent!r}: choose one of "
        f"{', '.join(TRAINING_OPPONENTS)} (to train against one registry model, "
        "set opponent_model_id in the config)"
    )


def evaluation_stage(opponent: str) -> str:
    """The stage a run training against `opponent` is evaluated against.

    Self-play is evaluated against the stationary opponent, since a win rate against
    drawn opponents would move with the draws.
    """
    return STATIONARY if opponent == SELF_PLAY else opponent


def seed_or_random(seed: int | None) -> int:
    """The seed itself, or a random one if None."""
    if seed is not None:
        return seed
    return int(np.random.SeedSequence().generate_state(1, dtype=np.uint32)[0])


class Opponent(Protocol):
    """Chooses the opponent's events for every room in one step. The states and the
    events are the game's (`GameAdapter`)."""

    def __call__(
        self,
        states: Sequence[State],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[Event]]:
        """One list of events per room.

        Args:
            states: Each room's current game state
            player_ids: Each room's opponent player ID
            sim_times_ms: Each room's sim time, in milliseconds
        """
        ...

    def reset(self, env_indices: Sequence[int]) -> None:
        """Forget what the opponent knows about the given envs' episodes."""
        ...


@runtime_checkable
class DeathListener(Protocol):
    """An opponent that is told when its players die.

    A player that dies and respawns within one server step is alive in every state
    the opponent is given, but the server has let go of its keys. The environment,
    which reads the deaths in the player stats, tells an opponent with this method.
    """

    def on_deaths(self, env_indices: Sequence[int]) -> None:
        """Note that the opponent's players in the given envs died in the last
        server step."""
        ...


class StationaryOpponent:
    """An opponent that sends nothing: it stands where it spawns."""

    def __call__(
        self,
        states: Sequence[State],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[Event]]:
        return [[] for _ in states]

    def reset(self, env_indices: Sequence[int]) -> None:
        return None


stationary_opponent = StationaryOpponent()
"""The stationary opponent; it keeps no state, so one instance serves all."""


def make_opponent(stage: str) -> Opponent:
    """The opponent for a stage.

    Args:
        stage: The stage, one of OPPONENT_STAGES

    Raises:
        ValueError: If the stage is not one of OPPONENT_STAGES
    """
    if stage == STATIONARY:
        return stationary_opponent
    raise ValueError(
        f"Unknown opponent stage {stage!r}: choose one of {', '.join(OPPONENT_STAGES)}"
    )
