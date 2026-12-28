"""Unit tests for the scenarios and the scenario deck (#425, scenario 1)."""

from collections import Counter
from pathlib import Path

import pytest
from pydantic import ValidationError

from bot.models.scenarios import (
    MAP_TYPES,
    Scenario,
    ScenarioDeck,
    ScenarioSpec,
    build_scenarios,
)

SERVER_MAPS = ("cavern", "default", "forest", "grove", "harbour", "quarry")
"""The maps of a server with more than ship, in the deck's order."""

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
        """AC1.1: on all 6 maps of a server, each round of 6 cards holds every map's
        scenario once. The same seed deals the same order, and another seed a
        different one."""
        scenarios = build_scenarios(ScenarioSpec(), SERVER_MAPS)
        assert scenarios == {m: [Scenario(m)] for m in SERVER_MAPS}
        deck = ScenarioDeck(scenarios, seed=11)
        assert deck.size == 6
        cards = deal(deck, 48)
        for start in range(0, 48, 6):
            assert Counter(cards[start : start + 6]) == Counter(
                Scenario(m) for m in SERVER_MAPS
            )

        assert deal(ScenarioDeck(scenarios, seed=11), 48) == cards
        assert deal(ScenarioDeck(scenarios, seed=12), 48) != cards

    def test_piles_give_maps_equal_shares(self) -> None:
        """A map with more cards than another still gets the same share, and its pile
        is dealt out before a card comes again."""
        many = [Scenario("cavern"), Scenario("quarry"), Scenario("forest")]
        deck = ScenarioDeck({"default": [Scenario("default")], "many": many}, seed=4)
        cards = deal(deck, 12)
        assert cards.count(Scenario("default")) == 6
        others = [c for c in cards if c != Scenario("default")]
        assert set(others[:3]) == set(others[3:]) == set(many)

    def test_maps_limit_the_deck(self) -> None:
        scenarios = build_scenarios(ScenarioSpec(maps=["default"]), SERVER_MAPS)
        assert scenarios == {"default": [Scenario("default")]}
        assert set(deal(ScenarioDeck(scenarios, 0), 10)) == {Scenario("default")}

    def test_scenario_from_info(self) -> None:
        scenario = Scenario("cavern")
        assert scenario.as_info() == {"map": "cavern"}
        assert Scenario.from_info({"map": "cavern"}) == scenario

    def test_no_maps_are_refused(self) -> None:
        with pytest.raises(ValueError, match="No maps to draw scenarios from"):
            build_scenarios(ScenarioSpec(), [])

    def test_map_the_server_lacks_is_refused(self) -> None:
        with pytest.raises(ValueError, match="scenarios.maps: default not among"):
            build_scenarios(ScenarioSpec(maps=["default"]), ["cavern"])


class TestScenarioSpec:
    @pytest.mark.parametrize(
        ("values", "field", "message"),
        [
            ({"maps": ["cavern"]}, "maps", "'cavern' is not a map"),
            ({"maps": ["default", "default"]}, "maps", "listed more than once"),
            ({"maps": []}, "maps", "at least 1 item"),
            ({"weather": "on"}, "weather", "Extra inputs are not permitted"),
        ],
    )
    def test_invalid_specs_are_refused(
        self, values: dict[str, object], field: str, message: str
    ) -> None:
        with pytest.raises(ValidationError) as error:
            ScenarioSpec.model_validate(values)
        assert field in str(error.value)
        assert message in str(error.value)
