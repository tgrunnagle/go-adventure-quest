"""Environment module for Adventure Quest RL training.

This module provides the stepped vector environment, which trains on the
game server's stepped rooms through Stable-Baselines3's `VecEnv` interface. The
server must run with TRAINING_STEP_API_ENABLED=true.

Usage:
    from stable_baselines3 import PPO

    from bot.game.quest import Quest
    from bot.gym.quest_env import quest_env

    env = quest_env(Quest(), num_envs=8, http_url="http://localhost:4000", seed=0)
    model = PPO("MlpPolicy", env)
    model.learn(total_timesteps=100_000)
    env.close()
"""

from bot.gym.opponents import (
    OPPONENT_STAGES,
    Opponent,
    OpponentStage,
    StationaryOpponent,
    make_opponent,
    stationary_opponent,
)
from bot.gym.stepped_env import (
    RoomStepError,
    SimTimeMismatchError,
    SteppedEnvError,
    SteppedVecEnv,
    TrainingStepAPIDisabledError,
)

__all__ = [
    "OPPONENT_STAGES",
    "Opponent",
    "OpponentStage",
    "StationaryOpponent",
    "make_opponent",
    "RoomStepError",
    "SimTimeMismatchError",
    "SteppedEnvError",
    "SteppedVecEnv",
    "TrainingStepAPIDisabledError",
    "stationary_opponent",
]
