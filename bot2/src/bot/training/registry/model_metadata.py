"""Model metadata Pydantic models for the model registry.

This module defines the data models for tracking model versions, training metrics,
and metadata in the model registry system.
"""

from collections.abc import Sequence
from datetime import datetime
from enum import StrEnum
from typing import Annotated, Any

from pydantic import (
    AfterValidator,
    BaseModel,
    ConfigDict,
    Field,
    model_validator,
)

from bot.game import REMOVED_GAME, GameName, check_game
from bot.models import DEFAULT_TICKS_PER_STEP, MAX_TICKS_PER_STEP, TICK_MS


class ModelFormat(StrEnum):
    """How a registry entry's weights are stored.

    Attributes:
        NATIVE: A checkpoint of the in-repo PPO network, which predates the
            SB3 format; such entries still list but no longer load
        SB3: The archive written by Stable-Baselines3's `PPO.save`
    """

    NATIVE = "native"
    SB3 = "sb3"


class TrainingMetrics(BaseModel):
    """Metrics captured during training.

    These metrics track the performance of a trained model and are used
    to compare models across generations.

    Attributes:
        total_episodes: Number of episodes completed during training
        total_timesteps: Total environment steps collected
        average_reward: Mean episode reward during training
        average_episode_length: Mean episode length in timesteps
        win_rate: Percentage of episodes won (0.0 to 1.0)
        average_kills: Mean kills per episode
        average_deaths: Mean deaths per episode
        kills_deaths_ratio: Ratio of kills to deaths (the "better" metric)
    """

    model_config = ConfigDict(frozen=True)

    total_episodes: int = Field(ge=0, description="Number of episodes completed")
    total_timesteps: int = Field(ge=0, description="Total environment steps collected")
    average_reward: float = Field(description="Mean episode reward")
    average_episode_length: float = Field(ge=0, description="Mean episode length")
    win_rate: float = Field(
        ge=0.0, le=1.0, description="Percentage of episodes won (0.0 to 1.0)"
    )
    average_kills: float = Field(ge=0, description="Mean kills per episode")
    average_deaths: float = Field(ge=0, description="Mean deaths per episode")
    kills_deaths_ratio: float = Field(
        ge=0, description="Ratio of kills to deaths (K/D ratio)"
    )


class PlayCounts(BaseModel):
    """What the model did in an evaluation's episodes.

    Attributes:
        avg_reward: Reward per episode
        avg_kills: Its kills per episode; in the quest, heroes killed that it had harmed
        avg_deaths: Its own deaths per episode
        avg_damage: Damage it dealt per episode, in health points; 0 in a game without
            damage
    """

    model_config = ConfigDict(frozen=True, extra="forbid")

    avg_reward: float = Field(description="Reward per episode")
    avg_kills: float = Field(ge=0, description="Kills per episode")
    avg_deaths: float = Field(ge=0, description="Own deaths per episode")
    avg_damage: float = Field(ge=0, description="Damage dealt per episode")

    def describe(self) -> str:
        """The counts in one line."""
        return (
            f"per episode {self.avg_damage:.1f} damage, {self.avg_kills:.2f} kills, "
            f"{self.avg_deaths:.2f} deaths, reward {self.avg_reward:.2f}"
        )


class OpponentEvaluation(BaseModel):
    """A model's measured win rate against one opponent, or several copies of it.

    Counts come from evaluation episodes with actions sampled from the policy; the
    interval is the 95% Wilson score interval of the win rate (wins over completed
    episodes, draws counted as not won).

    Attributes:
        opponent: The opponent evaluated against (a stage name, such as
            "stationary" or "scripted_hero", or a registry model's ID), or a
            comma-separated list of one per seat, as `model evaluate --opponent`
            takes it, when the seats had different opponents
        num_opponents: Players of that opponent in each room (as many as the
            list names, for a list); the party's heroes for a model of the quest,
            which wins when all are dead
        episodes: Episodes completed
        wins: Episodes the model won, by the rules of its game
        losses: Episodes the model lost
        draws: Episodes that nobody won, such as those that reached the step limit
        win_rate: wins / episodes
        win_rate_low: Lower bound of the 95% Wilson interval
        win_rate_high: Upper bound of the 95% Wilson interval
        play: What the model did in the episodes; None in metadata written before it existed
    """

    model_config = ConfigDict(frozen=True)

    opponent: str = Field(description="Opponent evaluated against")
    num_opponents: int = Field(default=1, ge=1, description="Opponents in each room")
    episodes: int = Field(ge=0, description="Episodes completed")
    wins: int = Field(ge=0, description="Episodes won")
    losses: int = Field(ge=0, description="Episodes lost")
    draws: int = Field(ge=0, description="Episodes drawn")
    win_rate: float = Field(ge=0.0, le=1.0, description="Wins over episodes")
    win_rate_low: float = Field(ge=0.0, le=1.0, description="95% Wilson lower bound")
    win_rate_high: float = Field(ge=0.0, le=1.0, description="95% Wilson upper bound")
    play: PlayCounts | None = Field(
        default=None, description="What the model did in the episodes"
    )

    @property
    def opponent_label(self) -> str:
        """The opponent for display, with how many there were if several."""
        if "," in self.opponent:
            seats = self.opponent.split(",")
        else:
            seats = [self.opponent] * self.num_opponents
        return seats_label(seats)


def seats_label(seats: Sequence[str]) -> str:
    """Who played the opponent seats, for display.

    One opponent shows as its name, several copies of one as "name xN", and
    different ones as "a + b".
    """
    if len(set(seats)) > 1:
        return " + ".join(seats)
    if len(seats) == 1:
        return seats[0]
    return f"{seats[0]} x{len(seats)}"


class NetworkArchitecture(BaseModel):
    """Neural network architecture parameters.

    These parameters define the structure of the saved model and are used
    to validate compatibility when loading models.

    Attributes:
        observation_size: Dimension of the observation vector
        action_size: Total number of action logits: the number of discrete
            actions for a native model, the sum of `action_dims` for an SB3 model
        action_dims: Choices per action component (SB3 models only)
        hidden_size: Size of shared feature extractor layers (native models). An SB3
            model keeps the defaults of this and the next two, which do not describe
            it; its layers are in the metadata's hyperparameters (`network`)
        actor_hidden: Size of actor head hidden layer (native models)
        critic_hidden: Size of critic head hidden layer (native models)
    """

    model_config = ConfigDict(frozen=True)

    observation_size: int = Field(gt=0, description="Observation vector dimension")
    action_size: int = Field(gt=0, description="Total number of action logits")
    action_dims: list[int] | None = Field(
        default=None, description="Choices per action component (SB3 models only)"
    )
    hidden_size: int = Field(gt=0, default=256, description="Shared hidden layer size")
    actor_hidden: int = Field(gt=0, default=128, description="Actor hidden layer size")
    critic_hidden: int = Field(
        gt=0, default=128, description="Critic hidden layer size"
    )


class ModelMetadata(BaseModel):
    """Metadata for a registered model.

    This model contains all the information needed to track, retrieve,
    and compare trained models in the registry.

    Attributes:
        model_id: Unique identifier for this model (e.g., "ppo_gen_003")
        generation: The registry's number for the model, in order of registration
        created_at: Timestamp when the model was registered
        training_duration_seconds: Total training time in seconds
        opponent_model_id: ID of the opponent model trained against; for a
            self-play snapshot, the pool's latest model when it was taken. None
            when there was no model opponent
        training_metrics: Performance metrics from training
        hyperparameters: PPO hyperparameters used during training, and the reward's
            settings
        architecture: Neural network architecture parameters
        checkpoint_path: Relative path to the serialized model file
        format: How the weights at checkpoint_path are stored; entries
            written before this field existed parse as native
        notes: Optional human-readable notes about this model
        evaluations: Measured win rates against opponents, first the one
            training_metrics comes from; empty in metadata written before it existed
        git_commit: Commit of the checkout that trained the model; None when it
            could not be read, and in metadata written before it existed
        decision_ticks: The model's decision interval in 20 ms ticks, the
            ticks_per_step it was trained at; a live bot of it decides at most
            every 20 x decision_ticks ms. 4 (80 ms) in metadata written before
            it existed, as every model of that time was trained at 4
        game: The game the model plays. Metadata without one is of the game that was
            removed, which is refused, as every game but those of `bot.game.GAMES`
        enemy_kinds: The kinds of enemies a model of the quest learned to play; None
            for a model of another game
    """

    model_config = ConfigDict(frozen=True)

    model_id: str = Field(description="Unique model identifier (e.g., ppo_gen_003)")
    generation: int = Field(ge=0, description="Number in order of registration, from 0")
    created_at: datetime = Field(description="Timestamp when model was registered")
    training_duration_seconds: float = Field(
        ge=0, description="Total training time in seconds"
    )
    opponent_model_id: str | None = Field(
        default=None, description="ID of opponent model trained against"
    )
    training_metrics: TrainingMetrics = Field(description="Performance metrics")
    hyperparameters: dict = Field(
        default_factory=dict, description="PPO hyperparameters used"
    )
    architecture: NetworkArchitecture = Field(description="Neural network architecture")
    checkpoint_path: str = Field(description="Relative path to serialized model file")
    format: ModelFormat = Field(
        default=ModelFormat.NATIVE, description="How the model weights are stored"
    )
    notes: str | None = Field(default=None, description="Optional notes about model")
    evaluations: list[OpponentEvaluation] = Field(
        default_factory=list, description="Measured win rates against opponents"
    )
    git_commit: str | None = Field(
        default=None, description="Commit of the checkout that trained the model"
    )
    decision_ticks: int = Field(
        default=DEFAULT_TICKS_PER_STEP,
        ge=1,
        # The ceiling of a training step, so every run's step can be recorded
        le=MAX_TICKS_PER_STEP,
        description="Decision interval in 20 ms ticks, as trained",
    )
    game: Annotated[GameName, AfterValidator(check_game)] = Field(
        description="The game the model plays"
    )
    enemy_kinds: list[str] | None = Field(
        default=None, description="Kinds of enemies a model of the quest plays"
    )

    @model_validator(mode="before")
    @classmethod
    def _name_the_game(cls, data: Any) -> Any:
        """Name the game of metadata from before games had names."""
        return {"game": REMOVED_GAME, **data} if isinstance(data, dict) else data

    @property
    def decision_interval_ms(self) -> int:
        """The least wall time between two decisions of a live bot of the model."""
        return TICK_MS * self.decision_ticks
