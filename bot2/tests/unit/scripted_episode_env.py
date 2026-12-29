"""A fake game env that plays a scripted list of one-life episodes, in the
spaces of the toy game.

Each scripted episode has a length and an outcome; rewards follow the default
reward function (+1 on the killing step of a win, -1 on the dying step of a
loss, -0.001 every step), and the episode's last step reports its return,
length, kills, deaths, outcome and damage in `info["episode"]`, as the stepped
environment does. A draw is
truncated at its length; a win or loss terminates. The script repeats once played
through.
"""

from dataclasses import dataclass
from typing import Any

import gymnasium as gym
import numpy as np
from gymnasium import spaces

from tests.unit.toy_game import ToyGame, ToyObserver

STEP_PENALTY = -0.001


@dataclass(frozen=True)
class ScriptedEpisode:
    length: int
    outcome: str
    damage: int = 0

    @property
    def episode_return(self) -> float:
        bonus = {"win": 1.0, "loss": -1.0}.get(self.outcome, 0.0)
        return bonus + STEP_PENALTY * self.length


class ScriptedEpisodeEnv(gym.Env[np.ndarray, np.ndarray]):
    """Plays its script of episodes in order, observations random."""

    metadata: dict[str, Any] = {"render_modes": []}

    def __init__(self, script: list[ScriptedEpisode]) -> None:
        super().__init__()
        self.observation_space = ToyObserver().observation_space()
        self.action_space = spaces.MultiDiscrete(list(ToyGame.action_dims))
        self.script = script
        self.resets = 0
        self.steps = 0
        self._index = -1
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
        self.resets += 1
        self._index = (self._index + 1) % len(self.script)
        self._steps = 0
        self._return = 0.0
        return self._observation(), {}

    def step(
        self, action: np.ndarray
    ) -> tuple[np.ndarray, float, bool, bool, dict[str, Any]]:
        episode = self.script[self._index]
        self.steps += 1
        self._steps += 1
        reward = STEP_PENALTY
        ended = self._steps >= episode.length
        if ended:
            reward += {"win": 1.0, "loss": -1.0}.get(episode.outcome, 0.0)
        self._return += reward
        info: dict[str, Any] = {}
        if ended:
            info["episode"] = {
                "r": self._return,
                "l": self._steps,
                "kills": int(episode.outcome == "win"),
                "deaths": int(episode.outcome == "loss"),
                "outcome": episode.outcome,
                "damage": episode.damage,
            }
        terminated = ended and episode.outcome != "draw"
        truncated = ended and episode.outcome == "draw"
        return self._observation(), reward, terminated, truncated, info
