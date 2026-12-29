"""Integration tests for the Bot Service with a real game server.

No shipped game has bot players that a model plays, so the bots here have a model of the
toy game and join rooms of the quest, where they can do nothing: what is tested is how a
bot joins, stays and leaves. How one plays is in tests/unit/service/test_bot_manager.py.

AC numbers refer to issue #353.
"""

import asyncio
import json
from collections.abc import AsyncGenerator
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Any

import httpx
import pytest
import websockets

from bot.game import GAMES
from bot.service.bot_manager import BotManager
from bot.service.bot_service import app, get_bot_manager
from bot.training.registry import ModelRegistry
from tests.conftest import requires_server, unique_room_name
from tests.unit.registry_models import add_sb3_model
from tests.unit.toy_game import TOY, ToyGame


def _ws_url(server_url: str) -> str:
    return server_url.replace("http://", "ws://") + "/ws"


@pytest.fixture
def registry(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> ModelRegistry:
    """A registry with `ppo_gen_000`, a model of the toy game."""
    monkeypatch.setitem(GAMES, TOY, ToyGame)
    registry = ModelRegistry(tmp_path / "registry")
    assert add_sb3_model(registry) == "ppo_gen_000"
    return registry


def _bot_config(player_name: str = "ApiBot") -> dict[str, str]:
    return {
        "bot_type": "neural_network",
        "model_id": "ppo_gen_000",
        "player_name": player_name,
    }


@asynccontextmanager
async def _bot_service(
    server_url: str, registry: ModelRegistry
) -> AsyncGenerator[httpx.AsyncClient]:
    """The HTTP API of a Bot Service for the game server."""
    manager = BotManager(
        registry=registry, http_url=server_url, ws_url=_ws_url(server_url)
    )
    app.dependency_overrides[get_bot_manager] = lambda: manager
    try:
        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=app), base_url="http://bot-service"
        ) as service:
            yield service
    finally:
        app.dependency_overrides.clear()
        await manager.shutdown()


async def _create_room(http: httpx.AsyncClient, prefix: str) -> dict:
    """Create a room over the API of the game server, and return the answer."""
    response = await http.post(
        "/api/createGame",
        json={
            "playerName": "Host",
            "roomName": unique_room_name(prefix),
            "mapType": "arena",
        },
    )
    return response.raise_for_status().json()


async def _leave(ws_url: str, room: dict[str, Any]) -> None:
    """Take the player who created the room out of it."""
    credentials = {key: room[key] for key in ("roomId", "playerId", "playerToken")}
    async with websockets.connect(ws_url) as ws:
        await ws.send(json.dumps({"type": "RejoinGame", "payload": credentials}))
        await ws.send(json.dumps({"type": "ExitGame", "payload": {}}))
        async with asyncio.timeout(10.0):
            async for message in ws:
                if json.loads(message)["type"] == "ExitGameResponse":
                    return


@pytest.mark.integration
class TestBotServiceApi:
    """The Bot Service over its HTTP API."""

    @requires_server
    async def test_spawned_bot_is_in_the_room(
        self, server_url: str, registry: ModelRegistry
    ) -> None:
        """AC2.1: when the spawn answers, the bot is in the room's state."""
        async with (
            httpx.AsyncClient(base_url=server_url) as http,
            _bot_service(server_url, registry) as service,
        ):
            room = await _create_room(http, "BotApi")
            response = await service.post(
                "/bots/spawn",
                json={
                    "room_code": room["roomCode"],
                    "room_password": room["roomPassword"],
                    "bot_config": _bot_config(),
                },
            )
            state = await http.get(
                f"/api/rooms/{room['roomId']}/state",
                headers={"X-Player-Token": room["playerToken"]},
            )

            assert response.status_code == 200, response.text
            assert "ApiBot" in state.text
            assert len(state.json()["objectStates"]) > 0
            bots = (await service.get("/bots")).json()
            assert [bot["bot_id"] for bot in bots] == [response.json()["bot_id"]]

    @requires_server
    async def test_spawn_bot_invalid_room_code(
        self, server_url: str, registry: ModelRegistry
    ) -> None:
        """AC2.2: the caller gets the server's 404 and its error."""
        async with _bot_service(server_url, registry) as service:
            response = await service.post(
                "/bots/spawn",
                json={
                    "room_code": "INVALID_ROOM_CODE_12345",
                    "room_password": "FAKE",
                    "bot_config": _bot_config(),
                },
            )

            assert response.status_code == 404
            assert response.json() == {
                "success": False,
                "bot_id": None,
                "error": "Room not found",
            }
            assert (await service.get("/bots")).json() == []

    @requires_server
    @pytest.mark.slow
    async def test_room_is_gone_after_the_last_person(
        self, server_url: str, registry: ModelRegistry
    ) -> None:
        """AC1.6: the bot plays on, and the cleanup removes the room. The bot then
        leaves the service, as no GameState comes."""
        async with (
            httpx.AsyncClient(base_url=server_url) as http,
            _bot_service(server_url, registry) as service,
        ):
            room = await _create_room(http, "BotAlone")
            response = await service.post(
                "/bots/spawn",
                json={
                    "room_code": room["roomCode"],
                    "room_password": room["roomPassword"],
                    "bot_config": _bot_config(),
                },
            )
            assert response.status_code == 200, response.text
            await _leave(server_url.replace("http://", "ws://") + "/ws", room)

            async def state() -> int:
                answer = await http.get(
                    f"/api/rooms/{room['roomId']}/state",
                    headers={"X-Player-Token": room["playerToken"]},
                )
                return answer.status_code

            # The room exists, but its creator is no longer in it
            assert await state() == 403
            async with asyncio.timeout(120):
                while await state() != 404:
                    await asyncio.sleep(1)
            async with asyncio.timeout(45):
                while (await service.get("/bots")).json():
                    await asyncio.sleep(1)

    @requires_server
    async def test_removed_bot_leaves_the_room(
        self, server_url: str, registry: ModelRegistry
    ) -> None:
        """It keeps no place there, where one it left behind would, and the service no
        longer lists it."""
        async with (
            httpx.AsyncClient(base_url=server_url) as http,
            _bot_service(server_url, registry) as service,
        ):
            room = await _create_room(http, "BotLeaves")

            async def heroes() -> int:
                state = await http.get(
                    f"/api/rooms/{room['roomId']}/state",
                    headers={"X-Player-Token": room["playerToken"]},
                )
                objects = state.raise_for_status().json()["objectStates"].values()
                return sum(o["objectType"] == "hero" for o in objects)

            async def spawn(name: str) -> str:
                response = await service.post(
                    "/bots/spawn",
                    json={
                        "room_code": room["roomCode"],
                        "room_password": room["roomPassword"],
                        "bot_config": _bot_config(name),
                    },
                )
                assert response.status_code == 200, response.text
                return response.json()["bot_id"]

            first, second = await spawn("First"), await spawn("Second")
            assert await heroes() == 3
            answer = await service.delete(f"/bots/{first}")
            assert answer.status_code == 200
            async with asyncio.timeout(5):
                while await heroes() > 2:
                    await asyncio.sleep(0.05)
            bots = (await service.get("/bots")).json()
            assert [(b["bot_id"], b["is_connected"]) for b in bots] == [(second, True)]
            assert (await service.delete(f"/bots/{first}")).status_code == 404
