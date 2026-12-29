"""An env with chosen spaces and one-step episodes, used only to build a PPO."""

from typing import Any

import gymnasium as gym
import numpy as np
from gymnasium import spaces

from tests.unit.toy_game import ToyGame

OBSERVATION_SIZE: int = ToyGame.observation_size
ACTION_DIMS: list[int] = list(ToyGame.action_dims)

OLD_SPACES: list[tuple[int, list[int]]] = [
    (OBSERVATION_SIZE + 1, ACTION_DIMS),
    (OBSERVATION_SIZE - 1, ACTION_DIMS),
    (OBSERVATION_SIZE, [3, 3]),
    (OBSERVATION_SIZE, [3, 2, 2]),
    (OBSERVATION_SIZE - 1, [3]),
]
"""(observation size, action dims) of models of the toy game that must be refused:
observations of other sizes, controls of other dims, and both."""


class FixedSpacesEnv(gym.Env[np.ndarray, np.ndarray]):
    """Zero observations and rewards; the toy game's spaces unless told otherwise."""

    def __init__(
        self,
        observation_size: int = OBSERVATION_SIZE,
        action_dims: list[int] | None = None,
    ) -> None:
        super().__init__()
        self.observation_space = spaces.Box(
            low=-1.0, high=1.0, shape=(observation_size,), dtype=np.float32
        )
        self.action_space = spaces.MultiDiscrete(action_dims or ACTION_DIMS)
        self._size = observation_size

    def reset(
        self, *, seed: int | None = None, options: dict[str, Any] | None = None
    ) -> tuple[np.ndarray, dict[str, Any]]:
        super().reset(seed=seed)
        return np.zeros(self._size, dtype=np.float32), {}

    def step(
        self, action: np.ndarray
    ) -> tuple[np.ndarray, float, bool, bool, dict[str, Any]]:
        return np.zeros(self._size, dtype=np.float32), 0.0, True, False, {}
