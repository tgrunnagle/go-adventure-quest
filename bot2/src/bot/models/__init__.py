"""Pydantic models for the bot game client.

This package provides type-safe data validation and serialization for all interactions
between the Python bot and the Go game server.

Usage:
    from bot.models import GameUpdate, RoomState
    from bot.models import CreateGameRequest, JoinGameResponse
"""

# HTTP API models
from bot.models.api import (
    BotAction,
    BotActionRequest,
    BotActionResponse,
    CreateGameRequest,
    CreateGameResponse,
    GetGameStateResponse,
    GetMapsResponse,
    GetRoomStatsResponse,
    JoinGameRequest,
    JoinGameResponse,
    MapInfo,
    PlayerStatsDTO,
)

# Constants
from bot.models.constants import (
    DEFAULT_TICKS_PER_STEP,
    MAX_TICKS_PER_STEP,
    TICK_MS,
)

# Game state models
from bot.models.game_state import (
    GameUpdate,
    GameUpdateEvent,
    RoomState,
)

# The room settings of a training run
from bot.models.room_settings import RoomSettings

# The scenarios a run's rooms draw
from bot.models.scenarios import (
    Scenario,
    ScenarioDeck,
    ScenarioSpec,
)

# WebSocket models
from bot.models.websocket import (
    ClientStateRequest,
    ErrorMessage,
    ExitGameRequest,
    ExitGameResponse,
    KeyStatusRequest,
    PlayerClickRequest,
    RejoinGameRequest,
    RejoinGameResponse,
    WebSocketMessage,
)

__all__ = [
    # Game State
    "GameUpdateEvent",
    "GameUpdate",
    "RoomState",
    "RoomSettings",
    "Scenario",
    "ScenarioDeck",
    "ScenarioSpec",
    # HTTP API
    "MapInfo",
    "GetMapsResponse",
    "CreateGameRequest",
    "CreateGameResponse",
    "JoinGameRequest",
    "JoinGameResponse",
    "PlayerStatsDTO",
    "GetRoomStatsResponse",
    "GetGameStateResponse",
    "BotAction",
    "BotActionRequest",
    "BotActionResponse",
    # WebSocket
    "WebSocketMessage",
    "KeyStatusRequest",
    "PlayerClickRequest",
    "ClientStateRequest",
    "RejoinGameRequest",
    "RejoinGameResponse",
    "ExitGameRequest",
    "ExitGameResponse",
    "ErrorMessage",
    # Constants
    "TICK_MS",
    "DEFAULT_TICKS_PER_STEP",
    "MAX_TICKS_PER_STEP",
]
