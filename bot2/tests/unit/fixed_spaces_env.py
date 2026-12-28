"""An env with chosen spaces and one-step episodes, used only to build a PPO."""

from typing import Any

import gymnasium as gym
import numpy as np
from gymnasium import spaces

from bot.game.controls import CONTROL_DIMS
from bot.game.observation.egocentric import EgocentricObservationConfig

GAME_OBSERVATION_SIZE: int = EgocentricObservationConfig().total_size
GAME_ACTION_DIMS: list[int] = list(CONTROL_DIMS)

OLD_SPACES: list[tuple[int, list[int]]] = [
    (416, GAME_ACTION_DIMS),
    (581, GAME_ACTION_DIMS),
    (282, GAME_ACTION_DIMS),
    (264, GAME_ACTION_DIMS),
    (255, GAME_ACTION_DIMS),
    (GAME_OBSERVATION_SIZE, [3, 2, 2, 3, 16]),
    (255, [3, 2, 2, 3, 16]),
    (250, [3, 2, 2, 3, 16]),
    (248, GAME_ACTION_DIMS),
    (GAME_OBSERVATION_SIZE, [3, 2, 2, 2, 16]),
    (248, [3, 2, 2, 2, 16]),
]
"""(observation size, action dims) of models that the registry must refuse: observations
of other sizes, controls of other dims, and both. The pairs with a current size or dims
differ in one space."""


class FixedSpacesEnv(gym.Env[np.ndarray, np.ndarray]):
    """Zero observations and rewards; the game's spaces unless told otherwise."""

    def __init__(
        self,
        observation_size: int = GAME_OBSERVATION_SIZE,
        action_dims: list[int] | None = None,
    ) -> None:
        super().__init__()
        self.observation_space = spaces.Box(
            low=-1.0, high=1.0, shape=(observation_size,), dtype=np.float32
        )
        self.action_space = spaces.MultiDiscrete(action_dims or GAME_ACTION_DIMS)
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
