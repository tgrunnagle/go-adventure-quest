"""Helpers of the tests of the archery's own environments."""

from collections.abc import Sequence

import numpy as np

from bot.bots.base_bot import BotAction, KeyboardKey
from bot.game.controls import CONTROL_DIMS, Controls, Move, Shoot
from bot.game.observation.egocentric import OWN_FEATURES, EgocentricObservationBuilder
from bot.game.reward import RewardConfig
from bot.gym.stepped_env import SteppedVecEnv
from bot.models import GameState
from tests.unit.fake_archery_server import FakeTrainingServer

NUM_ENVS = 8
REWARDS = RewardConfig(kill_reward=2.0, death_penalty=-1.5, timestep_penalty=-0.01)
OBSERVATION_SIZE = EgocentricObservationBuilder().size


def make_env(
    server: FakeTrainingServer,
    num_envs: int = NUM_ENVS,
    **kwargs: object,
) -> SteppedVecEnv:
    options: dict[str, object] = {"seed": 0, **kwargs}
    return SteppedVecEnv(
        num_envs=num_envs,
        http_url="http://fake",
        transport=server.transport,
        **options,  # ty: ignore[invalid-argument-type]
    )


class RecordingOpponent:
    """Presses one key in every room; records its calls and resets."""

    def __init__(self, key: KeyboardKey = "a") -> None:
        self.key = key
        self.calls: list[tuple[int, list[str], list[int]]] = []
        self.resets: list[list[int]] = []

    def __call__(
        self,
        states: Sequence[GameState],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[BotAction]]:
        self.calls.append((len(states), list(player_ids), list(sim_times_ms)))
        batch: list[list[BotAction]] = []
        for _ in states:
            batch.append([(self.key, True)])
        return batch

    def reset(self, env_indices: Sequence[int]) -> None:
        self.resets.append(list(env_indices))


def idle_actions(num_envs: int = NUM_ENVS) -> np.ndarray:
    return np.zeros((num_envs, len(CONTROL_DIMS)), dtype=np.int64)


def held_actions(num_envs: int = NUM_ENVS) -> np.ndarray:
    """Every env holds right, jump, dive and shoot at aim bucket 3."""
    action = Controls(move=Move.RIGHT, jump=True, dive=True, shoot=Shoot.HOLD, aim=3)
    return np.tile(np.array(action.to_action(), dtype=np.int64), (num_envs, 1))


def own(obs: np.ndarray, name: str) -> float:
    return float(obs[OWN_FEATURES.index(name)])
