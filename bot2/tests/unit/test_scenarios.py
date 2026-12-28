"""Unit tests for the scenarios and the scenario deck (#425, scenario 1)."""

import json
from collections import Counter
from pathlib import Path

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


def shipped_layouts() -> dict[str, list[str]]:
    """Each shipped map's layout, by map type, read from the backend's files."""
    layouts: dict[str, list[str]] = {}
    for path in sorted(_META.glob("*.json")):
        meta = json.loads(path.read_text(encoding="utf-8"))
        layout = (_META / meta["layout_file"]).read_text(encoding="utf-8")
        layouts[path.stem] = layout.splitlines()
    return layouts


def deal(deck: ScenarioDeck, cards: int) -> list[Scenario]:
    return [deck.deal() for _ in range(cards)]


class TestMapTypes:
    def test_match_backend(self) -> None:
        """MAP_TYPES lists the backend's map files, so a map added there fails
        until it is added here."""
        assert tuple(shipped_layouts()) == MAP_TYPES


_SCENARIOS_PER_MAP: dict[str, int] = {
    m: {"foundry": 16, "cloud_castle": 4}.get(m, 2) for m in MAP_TYPES
}
"""Each map's scenarios with every switch either: the Foundry varies three
hazards, Cloud Castle its crumbling platforms only, and the others none."""


class TestScenarioDeck:
    def test_equal_map_shares_and_full_coverage(self) -> None:
        """AC1.1: with every switch either on all 8 maps, the first 128 cards
        hold 16 per map: the Foundry's 16 scenarios once each, Cloud Castle's 4
        four times each, and each other map's 2 scenarios 8 times each. The same
        seed deals the same order, and another seed a different one."""
        scenarios = build_scenarios(ScenarioSpec(), shipped_layouts())
        assert sorted(scenarios) == sorted(MAP_TYPES)
        assert {m: len(s) for m, s in scenarios.items()} == _SCENARIOS_PER_MAP
        deck = ScenarioDeck(scenarios, seed=11)
        assert deck.size == 32
        cards = deal(deck, 128)
        assert Counter(c.map_type for c in cards) == dict.fromkeys(MAP_TYPES, 16)
        counts = Counter(cards)
        for map_type, allowed in scenarios.items():
            expected = 16 // _SCENARIOS_PER_MAP[map_type]
            assert {s: counts[s] for s in allowed} == dict.fromkeys(allowed, expected)
        # Each round of 8 deals every map once.
        for start in range(0, 128, 8):
            assert {c.map_type for c in cards[start : start + 8]} == set(MAP_TYPES)

        assert deal(ScenarioDeck(scenarios, seed=11), 128) == cards
        assert deal(ScenarioDeck(scenarios, seed=12), 128) != cards

    def test_switches_only_where_present(self) -> None:
        """AC1.2: no card turns a hazard off on a map without it; with spikes
        off and the rest either, the Foundry has 8 scenarios, all spikes off."""
        layouts = shipped_layouts()
        cards = deal(ScenarioDeck(build_scenarios(ScenarioSpec(), layouts), 3), 512)
        for card in cards:
            if card.map_type == "cloud_castle":
                assert (card.jump_pads, card.spikes) == (True, True)
            elif card.map_type != "foundry":
                assert (card.jump_pads, card.spikes, card.crumbling_platforms) == (
                    True,
                    True,
                    True,
                )
                assert card.disabled_features == []
        # The Foundry varies every hazard, and Cloud Castle its crumbling platforms.
        foundry = {c for c in cards if c.map_type == "foundry"}
        assert {c.spikes for c in foundry} == {True, False}
        assert {c.jump_pads for c in foundry} == {True, False}
        assert {c.crumbling_platforms for c in foundry} == {True, False}
        clouds = {c for c in cards if c.map_type == "cloud_castle"}
        assert {c.crumbling_platforms for c in clouds} == {True, False}

        scenarios = build_scenarios(ScenarioSpec(spikes="off"), layouts)
        assert len(scenarios["foundry"]) == 8
        assert len(scenarios["cloud_castle"]) == 4
        assert all(
            len(scenarios[m]) == 2
            for m in MAP_TYPES
            if m not in ("foundry", "cloud_castle")
        )
        cards = deal(ScenarioDeck(scenarios, 3), 256)
        foundry_cards = [c for c in cards if c.map_type == "foundry"]
        assert len(foundry_cards) == 32
        assert all(not c.spikes for c in foundry_cards)
        assert all("spikes" in c.disabled_features for c in foundry_cards)
        assert all(c.spikes for c in cards if c.map_type != "foundry")

    def test_fixed_switches_and_maps(self) -> None:
        """A switch on or off holds on every card, and maps limit the deck."""
        spec = ScenarioSpec(
            maps=["keep", "foundry"], sudden_death="off", jump_pads="on"
        )
        scenarios = build_scenarios(spec, shipped_layouts())
        assert list(scenarios) == ["foundry", "keep"]
        assert (len(scenarios["foundry"]), len(scenarios["keep"])) == (4, 1)
        for card in deal(ScenarioDeck(scenarios, 0), 40):
            assert card.jump_pads
            assert not card.sudden_death

    @pytest.mark.parametrize(
        ("blank", "message"),
        [
            (["foundry"], "No layout for foundry, which"),
            (["default", "foundry"], "No layout for default, foundry, which"),
        ],
    )
    def test_map_without_a_layout_is_refused(
        self, blank: list[str], message: str
    ) -> None:
        layouts = {"default": ["BB"], "foundry": ["JS"], "keep": ["BB"]}
        layouts.update(dict.fromkeys(blank, []))
        with pytest.raises(ValueError, match=message):
            build_scenarios(ScenarioSpec(maps=["default", "foundry"]), layouts)
        # A map the spec does not select may lack a layout.
        layouts["keep"] = []
        for map_type in blank:
            layouts[map_type] = ["BB"]
        build_scenarios(ScenarioSpec(maps=["default", "foundry"]), layouts)

    def test_scenario_from_info(self) -> None:
        info = {
            "map": "foundry",
            "sudden_death": True,
            "jump_pads": True,
            "spikes": False,
            "crumbling_platforms": True,
        }
        assert Scenario.from_info(info) == Scenario(
            "foundry",
            sudden_death=True,
            jump_pads=True,
            spikes=False,
            crumbling_platforms=True,
        )

    def test_map_the_server_lacks_is_refused(self) -> None:
        with pytest.raises(ValueError, match="scenarios.maps: keep not among"):
            build_scenarios(ScenarioSpec(maps=["keep"]), {"default": ["...."]})

    def test_scenario_as_info_and_settings(self) -> None:
        scenario = Scenario("foundry", False, False, True, False)
        assert scenario.as_info() == {
            "map": "foundry",
            "sudden_death": False,
            "jump_pads": False,
            "spikes": True,
            "crumbling_platforms": False,
        }
        settings = ScenarioSettings(lava_delay_sec=20).room_settings(scenario)
        assert settings.maps == ("foundry",)
        assert settings.create_fields() == {
            "disabledFeatures": ["jump_pads", "crumbling_platforms"],
        }
        assert Scenario.from_info(scenario.as_info()) == scenario
        lava = ScenarioSettings(lava_delay_sec=20).room_settings(Scenario("keep", True))
        assert lava.create_fields() == {"suddenDeath": True, "lavaDelaySec": 20}


class TestScenarioSpec:
    def test_yaml_on_and_off(self) -> None:
        """YAML reads a bare on and off as booleans; they are on and off."""
        spec = ScenarioSpec.model_validate(
            yaml.safe_load("jump_pads: on\nspikes: off\nsudden_death: either")
        )
        assert (spec.jump_pads, spec.spikes, spec.sudden_death) == (
            "on",
            "off",
            "either",
        )

    @pytest.mark.parametrize(
        ("values", "field", "message"),
        [
            ({"spikes": "maybe"}, "spikes", "'on', 'off' or 'either'"),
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
