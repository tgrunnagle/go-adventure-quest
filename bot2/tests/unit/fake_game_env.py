"""A fake game env with the stepped environment's spaces, for offline tests.

Observations are random values in the observation space of a game, and the action space
is the game's: the quest's unless told otherwise. Each episode lasts a fixed
number of steps and ends with `info["episode"]` holding its return, length,
kills, deaths and outcome, as the stepped environment reports them.
"""

from typing import Any

import gymnasium as gym
import numpy as np
from gymnasium import spaces

from bot.adapter import GameAdapter
from bot.game.quest import Quest

EPISODE_LENGTH = 32


class FakeGameEnv(gym.Env[np.ndarray, np.ndarray]):
    """Random observations in the space of a game, fixed-length episodes."""

    metadata: dict[str, Any] = {"render_modes": []}

    def __init__(
        self, episode_length: int = EPISODE_LENGTH, game: GameAdapter | None = None
    ) -> None:
        super().__init__()
        game = game or Quest()
        self.observation_space = game.new_observer().observation_space()
        self.action_space = spaces.MultiDiscrete(list(game.action_dims))
        self.episode_length = episode_length
        self._steps = 0
        self._return = 0.0

    def _observation(self) -> np.ndarray:
        return self.np_random.uniform(-1, 1, self.observation_space.shape).astype(
            np.float32
        )

    def reset(
        self, *, seed: int | None = None, options: dict[str, Any] | None = None
    ) -> tuple[np.ndarray, dict[str, Any]]:
        super().reset(seed=seed)
        self._steps = 0
        self._return = 0.0
        return self._observation(), {}

    def step(
        self, action: np.ndarray
    ) -> tuple[np.ndarray, float, bool, bool, dict[str, Any]]:
        self._steps += 1
        # Reward moving right, so the policy has something to learn.
        reward = 1.0 if int(action[0]) == 2 else 0.0
        self._return += reward
        truncated = self._steps >= self.episode_length
        info: dict[str, Any] = {}
        if truncated:
            info["episode"] = {
                "r": self._return,
                "l": self._steps,
                "kills": 2,
                "deaths": 1,
                "outcome": "win",
            }
        return self._observation(), reward, False, truncated, info
