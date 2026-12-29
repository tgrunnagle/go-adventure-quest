"""Neural network bot implementation for Adventure Quest.

The bot plays a model trained on controls, in the game of the model: each step it builds
the game's observation, asks the model for controls, and turns them into
game events through the control mapping, exactly as training does.
"""

import time
from collections.abc import Callable, Mapping
from dataclasses import dataclass
from typing import Any, Protocol

import numpy as np

from bot.adapter import Event, GameAdapter
from bot.client import GameClient
from bot.models import DEFAULT_TICKS_PER_STEP, TICK_MS, RoomState


class ControlsModel(Protocol):
    """A model that picks controls from an observation.

    A Stable-Baselines3 `PPO` with a `MultiDiscrete` action space
    of the game's action dims satisfies it.
    """

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, Any]:
        """Return one action (the controls' values) and the model state."""
        ...


def monotonic_ms() -> float:
    """A monotonic clock in milliseconds, for measuring intervals.

    `time.perf_counter` rather than `time.monotonic`, which on Windows can
    advance in steps of about 16 ms.
    """
    return time.perf_counter() * 1000.0


@dataclass
class NeuralNetBotConfig:
    """Configuration for neural network bot behavior.

    Attributes:
        observation_config: Observation layout; must match the model's
        deterministic: Take the model's most likely controls rather than
            sampling them
        decision_interval_ms: Least wall time between two decisions of a live
            bot (`NeuralNetBotRunner`). Defaults to the sim time one training
            step advances, the cadence the model was trained at
    """

    observation_config: Any | None = None
    deterministic: bool = True
    decision_interval_ms: float = TICK_MS * DEFAULT_TICKS_PER_STEP


class NeuralNetBot:
    """Bot that plays an SB3 model trained on controls."""

    def __init__(
        self,
        player_id: str,
        model: ControlsModel,
        game: GameAdapter,
        config: NeuralNetBotConfig | None = None,
    ) -> None:
        """Initialize the neural network bot.

        Args:
            player_id: Unique identifier for this bot's player
            model: Model that maps an observation to controls
            game: The game the model plays
            config: Optional configuration for tuning bot behavior
        """
        self.player_id = player_id
        self.current_state: RoomState | None = None
        self.model = model
        self.config = config or NeuralNetBotConfig()
        self.game = game
        self.observer = game.new_observer(self.config.observation_config)
        # What the control mapping starts from, and what the model chose.
        self._previous_controls = self.game.no_controls()
        self._chosen_controls = self.game.no_controls()

    def update_state(self, state: RoomState) -> None:
        """Update the bot's knowledge of its room."""
        self.current_state = state

    def decide_actions(self) -> list[Event]:
        """Choose controls with the model and map them to the game's events.

        The game's times are read at the state's sim time.

        Returns:
            The control mapping's events for this step (none while the player is not
            yet in the game)

        Raises:
            ValueError: If the state has no sim time
        """
        room = self.current_state
        if room is None:
            return []
        player_ids = self.game.player_ids(room.objects)
        if self.player_id not in player_ids:
            return []

        now_ms = room.require_sim_time_ms()
        # The room's state has every object, so there is no earlier one to add to
        state = self.game.parse_state(
            room.objects, player_ids, None, (room.canvas_size_x, room.canvas_size_y)
        )
        observation = self.observer.build(
            state, self.player_id, now_ms, self._chosen_controls
        )
        action, _ = self.model.predict(
            observation, deterministic=self.config.deterministic
        )
        wanted = self.game.controls_from_action(np.asarray(action).reshape(-1).tolist())
        events = self.game.map_controls(
            self._previous_controls, wanted, state, self.player_id, now_ms
        )
        self._previous_controls = self.game.controls_in_effect(
            wanted, state, self.player_id
        )
        self._chosen_controls = wanted
        return events

    def reset(self) -> None:
        """Forget the previous controls, for a new game or episode."""
        self._previous_controls = self.game.no_controls()
        self._chosen_controls = self.game.no_controls()


async def send_bot_action(client: GameClient, action: Mapping[str, Any]) -> None:
    """Send one action of the training step API (`GameAdapter.event_to_json`) through a
    game client.

    Raises:
        ValueError: If the action is of another type than key, click and direction
    """
    match action["type"]:
        case "key":
            await client.send_keyboard_input(action["key"], action["isDown"])
        case "click":
            await client.send_mouse_input(
                "right" if action["button"] == 2 else "left",
                action["isDown"],
                action["x"],
                action["y"],
            )
        case "direction":
            await client.send_direction(action["direction"])
        case other:
            raise ValueError(f"Unknown type of action: {other!r}")


class NeuralNetBotRunner:
    """Runs a neural network bot connected to a game server.

    Decides at most once per decision interval, the length of a step in a
    live room, and skips the states that arrive in between. Without the limit
    the bot's own input would prompt its next decision, since the server
    answers every key event with a new state.

    Sends every event the bot returns. The control mapping already decides
    what to send, and deliberately re-sends a held move key every step.
    """

    def __init__(
        self,
        model: ControlsModel,
        game: GameAdapter,
        client: GameClient | None = None,
        config: NeuralNetBotConfig | None = None,
        clock_ms: Callable[[], float] = monotonic_ms,
    ) -> None:
        """Initialize the bot runner.

        Args:
            model: Model that maps an observation to controls
            game: The game the model plays
            client: GameClient for server communication (can be set later)
            config: Optional configuration for the neural net bot
            clock_ms: Monotonic time in milliseconds, which times the decision
                interval
        """
        self.client = client
        self.model = model
        self.game = game
        self.config = config or NeuralNetBotConfig()
        self.bot: NeuralNetBot | None = None
        self._clock_ms = clock_ms
        self._last_decision_ms: float | None = None

    async def on_game_state(self, state: RoomState) -> None:
        """Handle a game state update: decide and send this step's events.

        A state that arrives less than the decision interval after the last
        decision is skipped: nothing is sent and the bot does not see it.

        Args:
            state: Current game state from the server

        Raises:
            ValueError: If the client is not set, client's player_id is not set
                or the state has no sim time
        """
        if self.client is None:
            raise ValueError("Client must be set before calling on_game_state")
        if self.bot is None:
            if self.client.player_id is None:
                raise ValueError(
                    "Client player_id must be set before calling on_game_state"
                )
            self.bot = NeuralNetBot(
                self.client.player_id, self.model, self.game, self.config
            )

        now_ms = self._clock_ms()
        if (
            self._last_decision_ms is not None
            and now_ms - self._last_decision_ms < self.config.decision_interval_ms
        ):
            return
        self._last_decision_ms = now_ms

        self.bot.update_state(state)
        for event in self.bot.decide_actions():
            await send_bot_action(self.client, self.game.event_to_json(event))

    def reset(self) -> None:
        """Reset the bot runner state for a new game/episode.

        The next state is decided on at once.
        """
        self._last_decision_ms = None
        if self.bot is not None:
            self.bot.reset()
