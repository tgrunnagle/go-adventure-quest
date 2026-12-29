"""The training framework plays any game through its `GameAdapter`."""

import ast
from pathlib import Path

import numpy as np
import pytest
from gymnasium import spaces

import bot
from bot.adapter import GameAdapter, require_player_learner
from bot.game import DEFAULT_GAME, game_named
from bot.gym.model_opponent import ModelOpponent
from bot.gym.stepped_env import SteppedVecEnv
from tests.unit.fake_training_server import FakeTrainingServer
from tests.unit.toy_game import LEFT, RIGHT, WALK_LEFT, WALK_RIGHT, ToyGame, actions


class WalkLeft:
    """A policy of the toy that always walks left."""

    def __init__(self) -> None:
        self.observations: list[list[float]] = []

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, None]:
        self.observations.extend(observation.tolist())
        return actions(WALK_LEFT, len(observation)), None


def test_another_game_plays_in_the_stepped_env() -> None:
    """A game that shares nothing with a shipped one, against a model of its own."""
    game: GameAdapter = ToyGame()
    server, policy = FakeTrainingServer(), WalkLeft()
    env = SteppedVecEnv(
        num_envs=1,
        http_url="http://toy",
        transport=server.transport,
        opponent=ModelOpponent(lambda _: policy, lambda *_: "model", game=game),
        game=game,
        max_episode_steps=5,
    )
    assert env.action_space == spaces.MultiDiscrete([3, 2])
    assert np.asarray(env.reset()).tolist() == [[10.0, 0.0, 0.0, 0.0]]

    for step in range(1, 5):
        observation, rewards, dones, _ = env.step(actions(WALK_RIGHT))
        assert np.asarray(observation).tolist() == [[10.0 - 2 * step, 1.0, 0.0, 0.0]]
        assert rewards.tolist() == pytest.approx([-0.001])
        assert not dones[0]
    observation, _, dones, infos = env.step(actions(WALK_RIGHT))

    assert dones[0]
    assert infos[0]["terminal_observation"].tolist() == [0.0, 1.0, 0.0, 0.0]
    assert infos[0]["termination_reason"] == "max_timesteps"
    assert infos[0]["episode"]["r"] == pytest.approx(-0.005)
    # The next episode has begun, with nothing held
    assert np.asarray(observation).tolist() == [[10.0, 0.0, 0.0, 0.0]]
    # A held key is sent once
    assert server.rooms[0].received_actions == [
        {"agent-0": [RIGHT], "opponent-0": [LEFT]},
        *[{}] * 4,
    ]
    assert policy.observations == [
        [-10.0, 0.0, 0.0, 0.0],
        *[[-10.0 + 2 * i, -1.0, 0.0, 0.0] for i in range(1, 5)],
    ]
    env.close()


@pytest.mark.parametrize(
    "module",
    [
        "adapter.py",
        "gym/stepped_env.py",
        "gym/model_opponent.py",
        "bots/neural_net_bot.py",
        "gym/opponents.py",
        "config/ppo_config.py",
        "service/bot_manager.py",
        "service/websocket_bot.py",
        "training/registry/model_registry.py",
        "training/opponent_pool.py",
        "training/self_play.py",
    ],
)
def test_framework_knows_the_game_by_its_adapter_only(module: str) -> None:
    source = Path(bot.__path__[0], module).read_text(encoding="utf-8")
    imported = {
        node.module
        for node in ast.walk(ast.parse(source))
        if isinstance(node, ast.ImportFrom) and node.module
    }
    assert imported, "no imports found"
    assert [name for name in imported if name.startswith("bot.game.")] == []


def test_default_game() -> None:
    game = game_named(DEFAULT_GAME)
    assert game.name == "quest"
    assert game.new_observer().observation_space().shape == (game.observation_size,)
    held = game.controls_from_action([0] * len(game.action_dims))
    assert held == game.no_controls()


@pytest.mark.parametrize("what", ["self_play", "A model opponent"])
def test_learner_that_is_no_player_is_refused(what: str) -> None:
    """AC2.3: a tool asks the adapter, whatever the game is called."""
    require_player_learner(ToyGame(), what)
    with pytest.raises(ValueError, match=f"{what} needs a game .*game: quest"):
        require_player_learner(game_named("quest"), what)
