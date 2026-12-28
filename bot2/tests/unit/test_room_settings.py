"""Unit tests for a run's room settings (`RoomSettings`, #423)."""

from dataclasses import fields
from typing import Any

import pytest
from pydantic import ValidationError

from bot.models import RoomSettings
from bot.models.room_settings import ROOM_SETTING_FIELDS
from bot.training.lineups.spec import LineupSpec
from bot.training.orchestrator_config import TrainingGameConfig


class TestRoomSettingsMaps:
    """Which map each room plays."""

    def test_default_map(self) -> None:
        settings = RoomSettings()
        assert settings.maps == ("default",)
        assert [settings.map_for(i) for i in range(3)] == ["default"] * 3

    def test_map_type_is_a_list_of_one(self) -> None:
        assert RoomSettings(map_type="quarry").maps == ("quarry",)

    def test_maps_round_robin_over_rooms(self) -> None:
        settings = RoomSettings(map_types=["cavern", "default", "quarry"])
        assert [settings.map_for(i) for i in range(7)] == [
            "cavern",
            "default",
            "quarry",
            "cavern",
            "default",
            "quarry",
            "cavern",
        ]

    def test_describe(self) -> None:
        assert RoomSettings().describe() == "maps default"
        settings = RoomSettings(map_types=["cavern", "default"])
        assert settings.describe() == "maps cavern, default"


class TestRoomSettingsValidation:
    """Settings that break a rule are refused, naming the field."""

    @pytest.mark.parametrize(
        ("values", "field", "message"),
        [
            (
                {"map_type": "quarry", "map_types": ["cavern"]},
                "map_type and map_types",
                "set one of them",
            ),
            ({"map_types": []}, "map_types", "at least 1 item"),
            ({"map_type": ""}, "map_type", "at least 1 character"),
            ({"unknown": 1}, "unknown", "Extra inputs are not permitted"),
        ],
    )
    def test_refused(self, values: dict[str, Any], field: str, message: str) -> None:
        with pytest.raises(ValidationError) as error:
            RoomSettings.model_validate(values)
        assert field in str(error.value)
        assert message in str(error.value)

    def test_round_trip(self) -> None:
        settings = RoomSettings(
            map_types=["cavern", "default"],
        )
        assert RoomSettings.model_validate(settings.model_dump()) == settings


class TestRoomSettingFields:
    """The configs that carry the settings flat carry every one of them."""

    def test_field_list_matches_the_model(self) -> None:
        assert set(ROOM_SETTING_FIELDS) == set(RoomSettings.model_fields)

    def test_game_config_carries_every_setting(self) -> None:
        config_fields = {f.name for f in fields(TrainingGameConfig)}
        assert set(ROOM_SETTING_FIELDS) <= config_fields

    def test_lineup_spec_carries_every_setting(self) -> None:
        assert set(ROOM_SETTING_FIELDS) <= set(LineupSpec.model_fields)

    def test_game_config_refuses_a_broken_setting_when_made(self) -> None:
        with pytest.raises(ValueError, match="game_config: map_type and map_types"):
            TrainingGameConfig(room_name="T", map_type="a", map_types=["b"])
