"""Integration tests for GameClient with real backend.

Tests cover:
- Creating games in REST mode
- Fetching game state after creation
- Submitting bot actions
- Getting kill/death statistics
- Staying connected without sending anything
"""

import asyncio
import functools

import pytest
import websockets

from bot.client import ClientMode, GameClient
from bot.models import RoomState
from tests.conftest import requires_server, unique_room_name


@pytest.mark.integration
class TestGameClientIntegration:
    """Integration tests for GameClient with real server."""

    @requires_server
    @pytest.mark.asyncio
    async def test_create_game_rest_mode(self, server_url: str) -> None:
        """Create a game in REST mode."""
        room_name = unique_room_name("CreateGame")
        client = GameClient(http_url=server_url, mode=ClientMode.REST)

        async with client:
            response = await client.create_game(
                player_name="IntegrationTestBot",
                room_name=room_name,
                map_type="arena",
                training_mode=True,
                tick_rate_multiplier=10.0,
            )

            assert response.success is True
            assert response.room_id is not None
            assert response.player_id is not None
            assert client.room_id == response.room_id
            assert client.player_id == response.player_id

    @requires_server
    @pytest.mark.asyncio
    async def test_fetch_game_state_after_creation(self, server_url: str) -> None:
        """Fetch game state after creating a game."""
        room_name = unique_room_name("FetchState")
        client = GameClient(http_url=server_url, mode=ClientMode.REST)

        async with client:
            await client.create_game(
                player_name="IntegrationTestBot",
                room_name=room_name,
                map_type="arena",
                training_mode=True,
                tick_rate_multiplier=10.0,
            )

            state = await client.get_game_state()

            assert isinstance(state, RoomState)
            assert state.canvas_size_x > 0
            assert state.canvas_size_y > 0
            # Our player should be in the game
            assert client.player_id is not None
            assert client.player_id in state.objects

    @requires_server
    @pytest.mark.asyncio
    async def test_submit_bot_actions(self, server_url: str) -> None:
        """Submit bot actions to the server."""
        room_name = unique_room_name("SubmitActions")
        client = GameClient(http_url=server_url, mode=ClientMode.REST)

        async with client:
            await client.create_game(
                player_name="IntegrationTestBot",
                room_name=room_name,
                map_type="arena",
                training_mode=True,
                tick_rate_multiplier=10.0,
            )

            # Submit movement action (press right key)
            await client.send_keyboard_input("d", True)

            # Get state after action
            state = await client.get_game_state()

            # Should still have valid state
            assert isinstance(state, RoomState)
            assert client.player_id in state.objects

    @requires_server
    @pytest.mark.asyncio
    async def test_get_kill_death_statistics(self, server_url: str) -> None:
        """Get kill/death statistics from the server."""
        room_name = unique_room_name("GetStats")
        client = GameClient(http_url=server_url, mode=ClientMode.REST)

        async with client:
            await client.create_game(
                player_name="IntegrationTestBot",
                room_name=room_name,
                map_type="arena",
                training_mode=True,
                tick_rate_multiplier=10.0,
            )

            stats = await client.get_stats()

            # Should have stats for our player
            assert client.player_id is not None
            assert client.player_id in stats

            player_stats = stats[client.player_id]
            assert player_stats.kills >= 0
            assert player_stats.deaths >= 0

    @requires_server
    @pytest.mark.asyncio
    async def test_silent_client_stays_connected(
        self, server_url: str, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """AC2.2: a client that sends nothing for more than 30 s stays connected.

        The server closes a connection from which nothing came for 30 s, not even
        the answer to its pings.
        """
        # The library also sends pings of its own, which would hide that its answers
        # to those of the server are enough
        monkeypatch.setattr(
            websockets,
            "connect",
            functools.partial(websockets.connect, ping_interval=None),
        )
        client = GameClient(
            http_url=server_url,
            ws_url=server_url.replace("http://", "ws://") + "/ws",
            mode=ClientMode.WEBSOCKET,
        )

        async with client:
            await client.create_game(
                player_name="Silent",
                room_name=unique_room_name("Silent"),
                map_type="vale",
            )
            await client.wait_for_game_state(timeout=5.0)

            # Longer than the 30 s and the 10 s between two pings together
            with pytest.raises(TimeoutError):
                await asyncio.wait_for(client.wait_closed(), timeout=42.0)

            # An update comes still, at the latest with the full one every 10 s
            updated = asyncio.Event()

            async def on_message(message: dict) -> None:
                if message.get("type") == "GameState":
                    updated.set()

            client.register_message_handler(on_message)
            await asyncio.wait_for(updated.wait(), timeout=15.0)
