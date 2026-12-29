"""FastAPI Bot Service for managing game bots.

This module provides the REST API layer for the Bot Service, exposing endpoints
for spawning bots, managing active bots, listing available models, controlling the
enemies of live rooms, and health checks.
"""

import logging
from contextlib import asynccontextmanager
from typing import Annotated

from fastapi import Depends, FastAPI, Header, HTTPException, Response, status
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

from bot.service.bot_manager import (
    BotInfo,
    BotManager,
    SpawnBotRequest,
    SpawnBotResponse,
)
from bot.service.enemy_controller import EnemyManager
from bot.training.registry import ModelMetadata

logger = logging.getLogger(__name__)

# Global manager instances (initialized in __main__.py)
_bot_manager: BotManager | None = None
_enemy_manager: EnemyManager | None = None


def get_bot_manager() -> BotManager:
    """Dependency that provides the BotManager instance."""
    if _bot_manager is None:
        raise RuntimeError("BotManager not initialized")
    return _bot_manager


def set_bot_manager(manager: BotManager) -> None:
    """Set the global BotManager instance (called from __main__.py)."""
    global _bot_manager
    _bot_manager = manager


def get_enemy_manager() -> EnemyManager:
    """Dependency that provides the EnemyManager instance."""
    if _enemy_manager is None:
        raise RuntimeError("EnemyManager not initialized")
    return _enemy_manager


def set_enemy_manager(manager: EnemyManager) -> None:
    """Set the global EnemyManager instance (called from __main__.py)."""
    global _enemy_manager
    _enemy_manager = manager


@asynccontextmanager
async def lifespan(app: FastAPI):
    """Application lifespan handler for startup/shutdown events."""
    yield
    # Shutdown: cleanup bot manager
    if _bot_manager is not None:
        logger.info("Shutting down bot manager...")
        await _bot_manager.shutdown()
    if _enemy_manager is not None:
        await _enemy_manager.shutdown()


app = FastAPI(
    title="Bot Service",
    description="Service for spawning and managing game bots",
    version="0.1.0",
    lifespan=lifespan,
)


@app.get("/health")
def health_check() -> dict[str, str]:
    """Health check endpoint."""
    return {"status": "healthy"}


@app.get("/bots/models", response_model=list[ModelMetadata])
def list_models(
    manager: Annotated[BotManager, Depends(get_bot_manager)],
) -> list[ModelMetadata]:
    """List the models that neural network bots can play."""
    return manager.list_models()


@app.post(
    "/bots/spawn",
    response_model=SpawnBotResponse,
    # The refusals; that of a join can have any status the game server answers with
    responses={
        code: {"model": SpawnBotResponse}
        for code in (400, 404, 409, 429, 500, 503, 504)
    },
)
async def spawn_bot(
    request: SpawnBotRequest,
    manager: Annotated[BotManager, Depends(get_bot_manager)],
    x_forwarded_for: Annotated[str | None, Header()] = None,
) -> JSONResponse:
    """Spawn a bot to join a game room.

    Answers once the bot has joined, or with an error status and the reason. The
    bot's join carries the X-Forwarded-For of this request.
    """
    response = await manager.spawn_bot(request, x_forwarded_for)
    headers = {"Retry-After": response.retry_after} if response.retry_after else None
    return JSONResponse(
        response.model_dump(), status_code=response.status_code, headers=headers
    )


@app.delete("/bots/{bot_id}")
async def delete_bot(
    bot_id: str,
    manager: Annotated[BotManager, Depends(get_bot_manager)],
    room_code: str | None = None,
) -> dict[str, bool]:
    """Remove a bot from its game.

    With room_code, only a bot of that room; a bot of another room is not found.
    """
    success = await manager.destroy_bot(bot_id, room_code)
    if not success:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Bot {bot_id} not found",
        )
    return {"success": True}


@app.get("/bots", response_model=list[BotInfo])
def list_bots(
    manager: Annotated[BotManager, Depends(get_bot_manager)],
    room_code: str | None = None,
) -> list[BotInfo]:
    """List the active bots in the order they joined.

    With room_code, only the bots of that room.
    """
    return manager.list_bots(room_code)


@app.get("/bots/{bot_id}", response_model=BotInfo)
def get_bot(
    bot_id: str,
    manager: Annotated[BotManager, Depends(get_bot_manager)],
) -> BotInfo:
    """Get information about a specific bot."""
    bot = manager.get_bot(bot_id)
    if bot is None:
        raise HTTPException(
            status_code=status.HTTP_404_NOT_FOUND,
            detail=f"Bot {bot_id} not found",
        )
    return bot


CONTROL_ENEMIES_PATH = "/enemies/control"


class ControlEnemiesRequest(BaseModel):
    """What the game server asks for: a controller for the enemies of a room.

    Attributes:
        room_id: ID of the room
        control_token: What the controller proves itself to the game server with, once.
            It must not be logged
    """

    room_id: str = Field(min_length=1)
    control_token: str = Field(min_length=1, repr=False)


@app.post(
    CONTROL_ENEMIES_PATH,
    status_code=status.HTTP_202_ACCEPTED,
    # No kind of enemy has a model, and the limit of rooms is reached
    responses={409: {}, 503: {}},
)
async def control_enemies(
    request: ControlEnemiesRequest,
    manager: Annotated[EnemyManager, Depends(get_enemy_manager)],
) -> Response:
    """Control the enemies of a live room.

    Answers before the controller has connected to the room.
    """
    return Response(status_code=manager.control(request.room_id, request.control_token))
