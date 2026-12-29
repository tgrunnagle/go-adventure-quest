"""Unit tests for bot Pydantic models.

Tests cover:
- Model validation with real game state JSON samples
- Serialization produces valid JSON for server
- RoomState.from_update() adds the updates of a room up
- All imports work correctly
"""

import pytest

from bot.models import (
    BotActionRequest,
    CreateGameRequest,
    CreateGameResponse,
    GameUpdate,
    JoinGameRequest,
    KeyStatusRequest,
    PlayerClickRequest,
    RejoinGameRequest,
    RejoinGameResponse,
    RoomState,
    WebSocketMessage,
)


class TestGameUpdateModel:
    """Tests for GameUpdate model."""

    def test_parses_a_full_update(self) -> None:
        update = GameUpdate.model_validate(
            {
                "fullUpdate": True,
                "objectStates": {
                    "hero": {"id": "hero", "x": 1.5},
                    "wall": {"id": "wall"},
                },
                "events": [{"type": "GameStart", "data": {}}],
            }
        )

        assert update.full_update is True
        assert update.object_states["hero"] == {"id": "hero", "x": 1.5}
        assert "wall" in update.object_states
        assert [event.type for event in update.events] == ["GameStart"]
        assert update.sim_time_ms is None  # the sample has none

    def test_a_destroyed_object_is_null(self) -> None:
        update = GameUpdate.model_validate(
            {"fullUpdate": False, "objectStates": {"bolt": None, "hero": {}}}
        )
        assert update.object_states == {"bolt": None, "hero": {}}

    def test_null_events_are_none(self) -> None:
        update = GameUpdate.model_validate(
            {"fullUpdate": False, "objectStates": {}, "events": None}
        )
        assert update.events == []


class TestRoomState:
    """Tests for RoomState, which adds the updates of a room up."""

    FULL = GameUpdate.model_validate(
        {
            "fullUpdate": True,
            "objectStates": {
                "hero": {"id": "hero", "x": 100.0},
                "bolt": {"id": "bolt", "x": 300.0},
                "wall": {"id": "wall"},
            },
            "simTimeMs": 1500,
        }
    )

    def test_a_full_update_is_the_whole_state(self) -> None:
        before = RoomState(objects={"gone": {"id": "gone"}})
        state = RoomState.from_update(self.FULL, before, 1600, 900)
        assert set(state.objects) == {"hero", "bolt", "wall"}
        assert (state.canvas_size_x, state.canvas_size_y) == (1600, 900)
        assert state.require_sim_time_ms() == 1500
        assert not state.is_game_over

    def test_another_update_changes_what_it_names(self) -> None:
        before = RoomState.from_update(self.FULL)
        state = RoomState.from_update(
            GameUpdate.model_validate(
                {
                    "fullUpdate": False,
                    "objectStates": {"hero": {"id": "hero", "x": 150.0}, "bolt": None},
                    "simTimeMs": 1520,
                    "trainingComplete": True,
                }
            ),
            before,
        )
        assert state.objects == {
            "hero": {"id": "hero", "x": 150.0},
            "wall": {"id": "wall"},
        }
        assert state.require_sim_time_ms() == 1520
        assert state.is_game_over
        # The state before is unchanged
        assert before.objects["hero"]["x"] == 100.0

    def test_a_state_without_sim_time_is_refused_where_it_is_needed(self) -> None:
        state = RoomState.from_update(
            GameUpdate.model_validate({"fullUpdate": True, "objectStates": {}})
        )
        assert state.sim_time_ms is None
        with pytest.raises(ValueError, match="no sim time"):
            state.require_sim_time_ms()


class TestHTTPAPIModels:
    """Tests for HTTP API request/response models."""

    def test_create_game_request_serialization(self) -> None:
        """Test CreateGameRequest serializes with correct aliases."""
        request = CreateGameRequest.model_validate(
            {
                "roomName": "Test Room",
                "playerName": "TestBot",
                "mapType": "default",
            }
        )
        data = request.model_dump(by_alias=True)
        assert data["roomName"] == "Test Room"
        assert data["playerName"] == "TestBot"
        assert data["mapType"] == "default"

    def test_create_game_response_parsing(self) -> None:
        """Test CreateGameResponse parsing from server JSON."""
        data = {
            "success": True,
            "roomId": "room-123",
            "roomCode": "ABC123",
            "roomName": "Test Room",
            "roomPassword": "secret-pass",
            "playerId": "player-456",
            "playerToken": "secret-token",
            "canvasSizeX": 800,
            "canvasSizeY": 800,
        }
        response = CreateGameResponse.model_validate(data)
        assert response.success is True
        assert response.room_id == "room-123"
        assert response.room_code == "ABC123"
        assert response.room_password == "secret-pass"
        assert response.player_id == "player-456"
        assert response.player_token == "secret-token"
        assert response.canvas_size_x == 800

    def test_join_game_request_serialization(self) -> None:
        """Test JoinGameRequest serializes correctly."""
        request = JoinGameRequest.model_validate(
            {
                "roomCode": "ABC123",
                "playerName": "Joiner",
                "roomPassword": "SECRET",
            }
        )
        data = request.model_dump(by_alias=True)
        assert data["roomCode"] == "ABC123"
        assert data["playerName"] == "Joiner"
        assert data["roomPassword"] == "SECRET"

    def test_bot_action_request(self) -> None:
        """Test BotActionRequest with multiple actions."""
        request = BotActionRequest.model_validate(
            {
                "actions": [
                    {"type": "key", "key": "W", "isDown": True},
                    {"type": "direction", "direction": 1.57},
                    {
                        "type": "click",
                        "x": 400.0,
                        "y": 300.0,
                        "isDown": True,
                        "button": 0,
                    },
                ]
            }
        )
        data = request.model_dump(by_alias=True)
        assert len(data["actions"]) == 3
        assert data["actions"][0]["key"] == "W"
        assert data["actions"][0]["isDown"] is True
        assert data["actions"][1]["direction"] == 1.57
        assert data["actions"][2]["button"] == 0


class TestWebSocketModels:
    """Tests for WebSocket message models."""

    def test_key_status_request_serialization(self) -> None:
        """Test KeyStatusRequest serializes with correct alias."""
        request = KeyStatusRequest.model_validate({"key": "W", "isDown": True})
        data = request.model_dump(by_alias=True)
        assert data["key"] == "W"
        assert data["isDown"] is True

    def test_player_click_request(self) -> None:
        """Test PlayerClickRequest serialization."""
        request = PlayerClickRequest.model_validate(
            {"x": 400.0, "y": 300.0, "isDown": True, "button": 0}
        )
        data = request.model_dump(by_alias=True)
        assert data["x"] == 400.0
        assert data["y"] == 300.0
        assert data["isDown"] is True
        assert data["button"] == 0

    def test_rejoin_game_request(self) -> None:
        """Test RejoinGameRequest serialization."""
        request = RejoinGameRequest.model_validate(
            {
                "roomId": "room-123",
                "playerId": "player-456",
                "playerToken": "token-789",
            }
        )
        data = request.model_dump(by_alias=True)
        assert data["roomId"] == "room-123"
        assert data["playerId"] == "player-456"
        assert data["playerToken"] == "token-789"

    def test_rejoin_game_response_parsing(self) -> None:
        """Test RejoinGameResponse parsing."""
        data = {
            "success": True,
            "roomName": "Test Room",
            "roomCode": "ABC123",
            "playerName": "Bot",
            "playerId": "player-123",
        }
        response = RejoinGameResponse.model_validate(data)
        assert response.success is True
        assert response.room_name == "Test Room"
        assert response.player_id == "player-123"

    def test_websocket_message(self) -> None:
        """Test WebSocketMessage structure."""
        message = WebSocketMessage(
            type="Key",
            payload={"key": "W", "isDown": True},
        )
        data = message.model_dump()
        assert data["type"] == "Key"
        assert data["payload"]["key"] == "W"


class TestImports:
    """Tests to verify all imports work correctly."""

    def test_all_exports_importable(self) -> None:
        """Test all __all__ exports are importable."""
        from bot.models import __all__

        for name in __all__:
            # This will raise if import fails
            obj = getattr(__import__("bot.models", fromlist=[name]), name)
            assert obj is not None
