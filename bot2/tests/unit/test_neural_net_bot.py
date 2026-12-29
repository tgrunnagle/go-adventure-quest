"""Unit tests for the neural network bot, which plays an SB3 model in the model's game."""

from typing import Any
from unittest.mock import AsyncMock, MagicMock

import numpy as np
import pytest
from stable_baselines3 import PPO

from bot.bots import NeuralNetBot, NeuralNetBotConfig, NeuralNetBotRunner
from bot.bots.neural_net_bot import send_bot_action
from bot.client import GameClient
from bot.models import DEFAULT_TICKS_PER_STEP, TICK_MS, RoomState
from bot.training.orchestrator_config import OrchestratorConfig
from tests.unit.fake_game_env import FakeGameEnv
from tests.unit.toy_game import (
    HOP,
    IDLE,
    WALK_LEFT,
    WALK_RIGHT,
    ToyControls,
    ToyGame,
    tree_state,
    walker_state,
)

STEP_MS = TICK_MS * DEFAULT_TICKS_PER_STEP
"""Length of one training step, the runner's default decision interval."""

RIGHT_AND_HOP = (2, 1)


class StubModel:
    """Returns a fixed action and records what it was asked."""

    def __init__(self, action: tuple[int, int] = IDLE) -> None:
        self.action = action
        self.observations: list[list[float]] = []
        self.deterministic: list[bool] = []

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, Any]:
        self.observations.append(observation.tolist())
        self.deterministic.append(deterministic)
        return np.array(self.action), None


class FakeClock:
    """A clock in milliseconds that moves only when told to."""

    def __init__(self) -> None:
        self.now_ms = 0.0

    def __call__(self) -> float:
        return self.now_ms

    def advance(self, ms: float) -> None:
        self.now_ms += ms


def room(
    position: float = 0.0,
    *,
    player_id: str = "player-1",
    sim_time_ms: int | None = 0,
    **fields: Any,
) -> RoomState:
    """A room with the bot's player, another one 10 to the right of it, and a tree."""
    walkers = [
        walker_state(player_id, position, **fields),
        walker_state("other", position + 10),
    ]
    objects = {w["id"]: w for w in walkers} | {"tree": tree_state("tree", 3.0)}
    return RoomState(objects=objects, sim_time_ms=sim_time_ms)


def bot_of(model: Any, state: RoomState | None = None) -> NeuralNetBot:
    bot = NeuralNetBot("player-1", model, ToyGame())
    if state is not None:
        bot.update_state(state)
    return bot


class TestNeuralNetBot:
    """The bot plays through its game's observer and control mapping."""

    def test_sends_what_the_control_mapping_returns(self) -> None:
        """The previous controls of a decision are the ones chosen before it."""
        bot = bot_of(StubModel(WALK_RIGHT), room())
        assert bot.decide_actions() == ["right"]
        assert bot.decide_actions() == []

    def test_observes_at_the_sim_time_with_the_controls_chosen_last(self) -> None:
        model = StubModel(RIGHT_AND_HOP)
        bot = bot_of(model, room(sim_time_ms=1500, ready=2000.0))
        bot.decide_actions()
        bot.decide_actions()
        bot.reset()
        bot.decide_actions()
        assert model.observations == [
            [10.0, 0.0, 0.0, 0.5],
            [10.0, 1.0, 1.0, 0.5],
            [10.0, 0.0, 0.0, 0.5],
        ]

    def test_mapping_gets_the_sim_time(self) -> None:
        """The hop waits for the player to be ready."""
        bot = bot_of(StubModel(HOP), room(sim_time_ms=749, ready=750.0))
        assert bot.decide_actions() == []
        bot.update_state(room(sim_time_ms=750, ready=750.0))
        assert bot.decide_actions() == ["hop"]

    def test_continues_from_the_controls_in_effect(self) -> None:
        """A move that the server let go of is sent again."""
        bot = bot_of(StubModel(WALK_LEFT), room(held=True))
        assert bot.decide_actions() == ["left"]
        assert bot.decide_actions() == ["left"]

    def test_state_without_sim_time_raises(self) -> None:
        """The bot does not fall back to a clock of its own."""
        with pytest.raises(ValueError, match="no sim time"):
            bot_of(StubModel(), room(sim_time_ms=None)).decide_actions()

    def test_deterministic_by_default_and_configurable(self) -> None:
        model = StubModel()
        bot_of(model, room()).decide_actions()
        config = NeuralNetBotConfig(deterministic=False)
        sampling = NeuralNetBot("player-1", model, ToyGame(), config)
        sampling.update_state(room())
        sampling.decide_actions()
        assert model.deterministic == [True, False]

    def test_no_state_or_missing_player_sends_nothing(self) -> None:
        model = StubModel(WALK_RIGHT)
        bot = bot_of(model)
        assert bot.decide_actions() == []
        bot.update_state(room(player_id="someone-else"))
        assert bot.decide_actions() == []
        assert model.observations == []

    def test_reset_forgets_previous_controls(self) -> None:
        bot = bot_of(StubModel(WALK_RIGHT), room())
        assert bot.decide_actions() == ["right"]
        assert bot.decide_actions() == []
        bot.reset()
        assert bot.decide_actions() == ["right"]

    def test_plays_an_sb3_model(self) -> None:
        """A fresh PPO with the game's spaces drives the bot."""
        game = ToyGame()
        model = PPO("MlpPolicy", FakeGameEnv(game=game), seed=0, device="cpu")
        action, _ = model.predict(
            np.array([10, 0, 0, 0], np.float32), deterministic=True
        )
        state = game.parse_state(room().objects, ["player-1", "other"], None, (1, 1))
        expected = game.map_controls(
            ToyControls(),
            game.controls_from_action(action.tolist()),
            state,
            "player-1",
            0,
        )
        assert bot_of(model, room()).decide_actions() == expected


@pytest.fixture
def client() -> MagicMock:
    client = MagicMock(spec=GameClient)
    client.player_id = "player-1"
    client.send_keyboard_input = AsyncMock()
    client.send_mouse_input = AsyncMock()
    client.send_direction = AsyncMock()
    return client


class TestSendBotAction:
    """The actions of the training step API, over a live connection."""

    async def test_every_type(self, client: MagicMock) -> None:
        for button in (0, 2):
            await send_bot_action(
                client,
                {"type": "click", "button": button, "isDown": True, "x": 3, "y": 4},
            )
        await send_bot_action(client, {"type": "key", "key": "W", "isDown": False})
        await send_bot_action(client, {"type": "direction", "direction": 0.5})
        assert [c.args for c in client.send_mouse_input.await_args_list] == [
            ("left", True, 3, 4),
            ("right", True, 3, 4),
        ]
        client.send_keyboard_input.assert_awaited_once_with("W", False)
        client.send_direction.assert_awaited_once_with(0.5)

    async def test_unknown_type_is_refused(self, client: MagicMock) -> None:
        with pytest.raises(ValueError, match="'dance'"):
            await send_bot_action(client, {"type": "dance"})


class TestNeuralNetBotRunner:
    """The runner decides once per interval and sends every event of it."""

    async def test_sends_each_event(self, client: MagicMock) -> None:
        runner = NeuralNetBotRunner(StubModel(RIGHT_AND_HOP), ToyGame(), client)
        await runner.on_game_state(room())
        client.send_direction.assert_awaited_once_with(1.0)
        client.send_keyboard_input.assert_awaited_once_with("W", True)
        client.send_mouse_input.assert_not_awaited()

    async def test_sends_again_what_the_mapping_repeats(
        self, client: MagicMock
    ) -> None:
        clock = FakeClock()
        runner = NeuralNetBotRunner(StubModel(HOP), ToyGame(), client, clock_ms=clock)
        for _ in range(3):
            await runner.on_game_state(room())
            clock.advance(STEP_MS)
        assert client.send_keyboard_input.await_count == 3

    async def test_decides_at_interval(self, client: MagicMock) -> None:
        """States every tick for 1.6 s give one decision per 80 ms."""
        clock = FakeClock()
        model = StubModel(WALK_RIGHT)
        runner = NeuralNetBotRunner(model, ToyGame(), client, clock_ms=clock)
        for _ in range(80):
            await runner.on_game_state(room())
            clock.advance(20)
        assert len(model.observations) == pytest.approx(20, abs=1)

    async def test_decides_on_first_state_after_interval(
        self, client: MagicMock
    ) -> None:
        """The decision uses the state that ends the interval, not a skipped one."""
        clock = FakeClock()
        model = StubModel()
        runner = NeuralNetBotRunner(model, ToyGame(), client, clock_ms=clock)
        await runner.on_game_state(room(100))
        clock.advance(STEP_MS - 1)
        await runner.on_game_state(room(200))
        assert len(model.observations) == 1
        clock.advance(1)
        latest = room(300)
        await runner.on_game_state(latest)
        assert len(model.observations) == 2
        assert runner.bot is not None
        assert runner.bot.current_state is latest

    async def test_interval_is_configurable(self, client: MagicMock) -> None:
        clock = FakeClock()
        model = StubModel()
        config = NeuralNetBotConfig(decision_interval_ms=40)
        runner = NeuralNetBotRunner(model, ToyGame(), client, config, clock)
        for _ in range(4):
            await runner.on_game_state(room())
            clock.advance(20)
        assert len(model.observations) == 2

    def test_default_interval_is_one_training_step(self) -> None:
        step_ms = TICK_MS * OrchestratorConfig().ticks_per_step
        assert NeuralNetBotConfig().decision_interval_ms == step_ms == 80

    async def test_skipped_state_keeps_previous_controls(
        self, client: MagicMock
    ) -> None:
        """A skipped state sends nothing and leaves the controls alone."""
        clock = FakeClock()
        model = StubModel(WALK_RIGHT)
        runner = NeuralNetBotRunner(model, ToyGame(), client, clock_ms=clock)
        await runner.on_game_state(room())
        client.send_direction.assert_awaited_once_with(1.0)
        client.reset_mock()

        clock.advance(20)
        model.action = WALK_LEFT
        await runner.on_game_state(room())
        client.send_direction.assert_not_awaited()

        clock.advance(STEP_MS - 20)
        model.action = WALK_RIGHT
        await runner.on_game_state(room())
        client.send_direction.assert_not_awaited()

    async def test_decides_at_once_and_afresh_after_reset(
        self, client: MagicMock
    ) -> None:
        """A reset ends the interval, and forgets the controls."""
        model = StubModel(WALK_RIGHT)
        runner = NeuralNetBotRunner(model, ToyGame(), client, clock_ms=FakeClock())
        runner.reset()
        await runner.on_game_state(room())
        await runner.on_game_state(room())
        assert len(model.observations) == 1
        runner.reset()
        await runner.on_game_state(room())
        assert len(model.observations) == 2
        assert client.send_direction.await_count == 2

    async def test_requires_client(self) -> None:
        runner = NeuralNetBotRunner(StubModel(), ToyGame())
        with pytest.raises(ValueError, match="Client must be set"):
            await runner.on_game_state(room())

    async def test_requires_player_id(self, client: MagicMock) -> None:
        client.player_id = None
        runner = NeuralNetBotRunner(StubModel(), ToyGame(), client)
        with pytest.raises(ValueError, match="player_id must be set"):
            await runner.on_game_state(room())
