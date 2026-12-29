"""Integration tests for state transitions in ordinary (non-stepped) rooms.

These drive a live room of the quest, which ticks on its own clock, through `GameClient`
in REST mode, so they guard live-room behaviour and pass whether or not the
server enables the training step API.

Tests cover:
- Player position changes on movement input
- Every player's kill and death stats start at zero
- State consistency across many polls

Fights are not driven here: a live room ticks in real time, so they are not
reproducible. They are covered in stepped rooms (tests/integration/test_quest_env.py),
which run the same game code on a manual clock.
"""

import asyncio
import time
from collections.abc import Callable
from typing import Any

import numpy as np
import pytest

from bot.client import ClientMode, GameClient
from bot.models import RoomState
from tests.conftest import requires_server, unique_room_name

POLL_TIMEOUT_SEC = 3.0


async def _create_room(client: GameClient, prefix: str) -> str:
    """Create an ordinary training room and return the client's player ID."""
    await client.create_game(
        player_name="TestBot",
        room_name=unique_room_name(prefix),
        map_type="arena",
        training_mode=True,
    )
    assert client.player_id is not None
    return client.player_id


async def _poll_player(
    client: GameClient,
    player_id: str,
    condition: Callable[[dict[str, Any]], bool],
    timeout: float = POLL_TIMEOUT_SEC,
) -> dict[str, Any]:
    """Poll the room until the player's state meets a condition, and return the last
    one."""
    deadline = time.monotonic() + timeout
    while True:
        player = (await client.get_game_state()).objects[player_id]
        if condition(player) or time.monotonic() >= deadline:
            return player
        await asyncio.sleep(0.02)


@pytest.mark.integration
class TestPlayerMovement:
    """Movement input moves the player."""

    @requires_server
    async def test_hero_walks_the_held_way(self, server_url: str) -> None:
        """Right while the right key is held, then left."""
        async with GameClient(http_url=server_url, mode=ClientMode.REST) as client:
            player_id = await _create_room(client, "MovePos")
            start = (await client.get_game_state()).objects[player_id]

            await client.send_keyboard_input("D", True)
            right = await _poll_player(
                client, player_id, lambda p: p["x"] > start["x"] + 10
            )
            await client.send_keyboard_input("D", False)
            assert right["x"] > start["x"] + 10

            await client.send_keyboard_input("A", True)
            left = await _poll_player(client, player_id, lambda p: p["x"] < right["x"])
            await client.send_keyboard_input("A", False)
            assert left["x"] < right["x"]


@pytest.mark.integration
class TestStats:
    """Kill and death stats are tracked per player."""

    @requires_server
    async def test_stats_start_at_zero_for_every_player(self, server_url: str) -> None:
        async with GameClient(http_url=server_url, mode=ClientMode.REST) as host:
            host_id = await _create_room(host, "Stats")
            assert host.room_code is not None and host.room_password is not None
            async with GameClient(http_url=server_url, mode=ClientMode.REST) as guest:
                await guest.join_game("Guest", host.room_code, host.room_password)
                assert guest.player_id is not None

                stats = await host.get_stats()

                assert set(stats) == {host_id, guest.player_id}
                for player_stats in stats.values():
                    assert player_stats.kills == 0
                    assert player_stats.deaths == 0


@pytest.mark.integration
class TestStateConsistency:
    """Live states stay well formed while the player acts."""

    @requires_server
    async def test_state_consistency_across_polls(self, server_url: str) -> None:
        rng = np.random.default_rng(0)
        async with GameClient(http_url=server_url, mode=ClientMode.REST) as client:
            player_id = await _create_room(client, "StateConsist")
            for _ in range(30):
                key = str(rng.choice(["W", "A", "S", "D"]))
                await client.send_keyboard_input(key, bool(rng.integers(2)))
                state = await client.get_game_state()

                assert isinstance(state, RoomState)
                player = state.objects[player_id]
                assert 0 <= player["x"] <= state.canvas_size_x
                assert 0 <= player["y"] <= state.canvas_size_y
                await asyncio.sleep(0.02)
