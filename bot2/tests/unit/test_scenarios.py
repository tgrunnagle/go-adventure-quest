"""Unit tests for the scenarios and the scenario deck (#425, scenario 1)."""

from collections import Counter
from pathlib import Path
from typing import Literal

import pytest
import yaml
from pydantic import ValidationError

from bot.models.scenarios import (
    MAP_TYPES,
    Scenario,
    ScenarioDeck,
    ScenarioSettings,
    ScenarioSpec,
    build_scenarios,
)

_META = Path(__file__).resolve().parents[3] / "backend/pkg/server/game_maps/meta"


def deal(deck: ScenarioDeck, cards: int) -> list[Scenario]:
    return [deck.deal() for _ in range(cards)]


class TestMapTypes:
    def test_match_backend(self) -> None:
        """MAP_TYPES lists the backend's map files, so a map added there fails
        until it is added here."""
        assert tuple(sorted(p.stem for p in _META.glob("*.json"))) == MAP_TYPES


class TestScenarioDeck:
    def test_equal_map_shares_and_full_coverage(self) -> None:
        """AC1.1: with sudden death either on all 6 maps, the first 12 cards hold each
        map's 2 scenarios once. The same seed deals the same order, and another seed
        a different one."""
        scenarios = build_scenarios(ScenarioSpec(), MAP_TYPES)
        assert scenarios == {
            m: [Scenario(m, True), Scenario(m, False)] for m in MAP_TYPES
        }
        deck = ScenarioDeck(scenarios, seed=11)
        assert deck.size == 12
        cards = deal(deck, 48)
        # Every 12 cards hold each scenario once.
        for start in range(0, 48, 12):
            assert Counter(cards[start : start + 12]) == Counter(
                s for allowed in scenarios.values() for s in allowed
            )
        # Each round of 6 deals every map once.
        for start in range(0, 48, 6):
            assert {c.map_type for c in cards[start : start + 6]} == set(MAP_TYPES)

        assert deal(ScenarioDeck(scenarios, seed=11), 48) == cards
        assert deal(ScenarioDeck(scenarios, seed=12), 48) != cards

    @pytest.mark.parametrize("value", ["on", "off"])
    def test_fixed_switch_and_maps(self, value: Literal["on", "off"]) -> None:
        """A switch on or off holds on every card, and maps limit the deck."""
        spec = ScenarioSpec(maps=["keep", "hourglass"], sudden_death=value)
        scenarios = build_scenarios(spec, MAP_TYPES)
        assert scenarios == {
            m: [Scenario(m, value == "on")] for m in ("hourglass", "keep")
        }
        for card in deal(ScenarioDeck(scenarios, 0), 40):
            assert card.sudden_death == (value == "on")

    def test_scenario_from_info(self) -> None:
        info = {"map": "hourglass", "sudden_death": True}
        assert Scenario.from_info(info) == Scenario("hourglass", sudden_death=True)

    def test_no_maps_are_refused(self) -> None:
        with pytest.raises(ValueError, match="No maps to draw scenarios from"):
            build_scenarios(ScenarioSpec(), [])

    def test_map_the_server_lacks_is_refused(self) -> None:
        with pytest.raises(ValueError, match="scenarios.maps: keep not among"):
            build_scenarios(ScenarioSpec(maps=["keep"]), ["default"])

    def test_scenario_as_info_and_settings(self) -> None:
        scenario = Scenario("hourglass", False)
        assert scenario.as_info() == {"map": "hourglass", "sudden_death": False}
        settings = ScenarioSettings(lava_delay_sec=20).room_settings(scenario)
        assert settings.maps == ("hourglass",)
        assert settings.create_fields() == {}
        assert Scenario.from_info(scenario.as_info()) == scenario
        lava = ScenarioSettings(lava_delay_sec=20).room_settings(Scenario("keep", True))
        assert lava.create_fields() == {"suddenDeath": True, "lavaDelaySec": 20}


class TestScenarioSpec:
    @pytest.mark.parametrize("value", ["on", "off", "either"])
    def test_yaml_on_and_off(self, value: str) -> None:
        """YAML reads a bare on and off as booleans; they are on and off."""
        spec = ScenarioSpec.model_validate(yaml.safe_load(f"sudden_death: {value}"))
        assert spec.sudden_death == value

    @pytest.mark.parametrize(
        ("values", "field", "message"),
        [
            ({"sudden_death": "maybe"}, "sudden_death", "'on', 'off' or 'either'"),
            ({"maps": ["lava_lake"]}, "maps", "'lava_lake' is not a map"),
            ({"maps": ["keep", "keep"]}, "maps", "listed more than once"),
            ({"maps": []}, "maps", "at least 1 item"),
            ({"lava": "on"}, "lava", "Extra inputs are not permitted"),
        ],
    )
    def test_invalid_specs_are_refused(
        self, values: dict[str, object], field: str, message: str
    ) -> None:
        with pytest.raises(ValidationError) as error:
            ScenarioSpec.model_validate(values)
        assert field in str(error.value)
        assert message in str(error.value)

    @pytest.mark.parametrize(
        ("values", "message"),
        [
            (
                {"spec": {"sudden_death": "off"}, "lava_delay_sec": 4},
                "lava_delay_sec needs scenarios.sudden_death",
            ),
            (
                {"lava_delay_sec": 61},
                "lava_delay_sec\n  Input should be less than or equal to 60",
            ),
        ],
    )
    def test_invalid_settings_are_refused(
        self, values: dict[str, object], message: str
    ) -> None:
        with pytest.raises(ValidationError, match=message):
            ScenarioSettings.model_validate(values)
