"""Register small SB3 models, so that tests have a registry to draw from."""

from typing import Any

from stable_baselines3 import PPO

from bot.config import NetworkConfig
from bot.game import ARCHERY, QUEST, GameName
from bot.game.quest import Quest
from bot.models import DEFAULT_TICKS_PER_STEP
from bot.training.registry import (
    Difficulty,
    ModelRegistry,
    OpponentEvaluation,
    RecipeVersion,
    TrainingMetrics,
)
from tests.unit.fixed_spaces_env import FixedSpacesEnv
from tests.unit.toy_game import ToyGame


def add_sb3_model(
    registry: ModelRegistry,
    *,
    generation: int | None = None,
    seed: int = 0,
    hidden_sizes: tuple[int, ...] = (16,),
    total_timesteps: int = 0,
    env: FixedSpacesEnv | None = None,
    evaluations: list[OpponentEvaluation] | None = None,
    decision_ticks: int = DEFAULT_TICKS_PER_STEP,
    difficulty: Difficulty | None = None,
    champion: int | None = None,
    recipe: RecipeVersion | None = None,
    hyperparameters: dict | None = None,
    network: NetworkConfig | None = None,
    game: GameName = ARCHERY,
    enemy_kinds: list[str] | None = None,
) -> str:
    """Register an untrained model, as the next generation if None, and return its ID.

    `network` builds it, in place of `hidden_sizes` with SB3's defaults.
    """
    model = PPO(
        "MlpPolicy",
        env or FixedSpacesEnv(),
        seed=seed,
        device="cpu",
        n_steps=8,
        batch_size=8,
        policy_kwargs=(
            {"net_arch": list(hidden_sizes)}
            if network is None
            else network.policy_kwargs()
        ),
    )
    return registry.register_sb3_model(
        model=model,
        generation=generation,
        opponent_model_id=None,
        training_metrics=TrainingMetrics(
            total_episodes=0,
            total_timesteps=total_timesteps,
            average_reward=0.0,
            average_episode_length=0.0,
            win_rate=0.0,
            average_kills=0.0,
            average_deaths=0.0,
            kills_deaths_ratio=0.0,
        ),
        hyperparameters=hyperparameters or {},
        training_duration_seconds=0.0,
        evaluations=evaluations,
        decision_ticks=decision_ticks,
        difficulty=difficulty,
        champion=champion,
        recipe=recipe,
        game=game,
        enemy_kinds=enemy_kinds,
    )


def quest_spaces_env() -> FixedSpacesEnv:
    """An env with the spaces of the quest, to build a PPO with."""
    return FixedSpacesEnv(Quest.observation_size, list(Quest.action_dims))


def toy_spaces_env() -> FixedSpacesEnv:
    """An env with the spaces of the toy game, to build a PPO with."""
    return FixedSpacesEnv(ToyGame.observation_size, list(ToyGame.action_dims))


def add_quest_model(
    registry: ModelRegistry,
    enemy_kinds: tuple[str, ...] = ("skeleton", "archer", "brute"),
    **settings: Any,
) -> str:
    """`add_sb3_model` for a model that plays enemies of the quest."""
    return add_sb3_model(
        registry,
        env=quest_spaces_env(),
        game=QUEST,
        enemy_kinds=list(enemy_kinds),
        **settings,
    )
