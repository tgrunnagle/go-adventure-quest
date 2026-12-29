"""Register small SB3 models, so that tests have a registry to draw from."""

from collections.abc import Sequence
from typing import Any

import torch
from gymnasium import spaces
from stable_baselines3 import PPO

from bot.config import NetworkConfig
from bot.game import QUEST, GameName
from bot.game.quest import Quest
from bot.models import DEFAULT_TICKS_PER_STEP
from bot.training.registry import (
    ModelRegistry,
    OpponentEvaluation,
    TrainingMetrics,
)
from tests.unit.fixed_spaces_env import FixedSpacesEnv
from tests.unit.toy_game import TOY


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
    hyperparameters: dict | None = None,
    network: NetworkConfig | None = None,
    game: GameName = TOY,
    enemy_kinds: list[str] | None = None,
    always: Sequence[int] | None = None,
) -> str:
    """Register an untrained model of the toy game, as the next generation if None, and
    return its ID.

    `network` builds it, in place of `hidden_sizes` with SB3's defaults. It takes the
    action `always` whatever it sees, if one is given.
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
    if always is not None:
        layer = model.policy.action_net
        assert isinstance(layer, torch.nn.Linear)
        with torch.no_grad():
            layer.weight.zero_()
            chosen = torch.cat(
                [torch.eye(n)[a] for n, a in zip(_dims(model), always, strict=True)]
            )
            layer.bias.copy_(chosen * 100)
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
        game=game,
        enemy_kinds=enemy_kinds,
    )


def _dims(model: PPO) -> list[int]:
    space = model.action_space
    assert isinstance(space, spaces.MultiDiscrete)
    return space.nvec.tolist()


def quest_spaces_env() -> FixedSpacesEnv:
    """An env with the spaces of the quest, to build a PPO with."""
    return FixedSpacesEnv(Quest.observation_size, list(Quest.action_dims))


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
