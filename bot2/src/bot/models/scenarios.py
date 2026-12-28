"""Scenarios and the scenario deck: the maps and room settings a run's rooms draw.

A **scenario** is a map plus room settings that are on or off. Each such setting is a
**switch**; sudden death is the only one. A run's `ScenarioSpec` lists the maps it
allows and, for each switch, `on`, `off` or `either`.

The **scenario deck** deals the scenarios a run allows in a shuffled order that
gives each map an equal share: it deals maps in rounds of one card per map, in a
new shuffled order each round, and each map has its own pile of its scenarios,
dealt without replacement and reshuffled when empty. With sudden death `either`
each of the six shipped maps has 2 scenarios, so every 12 cards hold each once.

Nothing here talks to the server: the env passes the server's maps in.
"""

from __future__ import annotations

import itertools
from collections.abc import Collection, Mapping, Sequence
from dataclasses import dataclass
from typing import Any, Literal

import numpy as np
from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator

from bot.models.room_settings import (
    MAX_LAVA_DELAY_SEC,
    RoomSettings,
    check_names,
)

MAP_TYPES: tuple[str, ...] = (
    "default",
    "hourglass",
    "keep",
    "sky_islands",
    "switchback",
    "tower_1",
)
"""Every shipped map, as `mapType` names it: the files of the backend's
`game_maps/meta/`. A test compares the two, so a map added there fails until it is
added here."""

SWITCHES: tuple[str, ...] = ("sudden_death",)
"""The switches, in the order a scenario lists them."""

DEFAULT_SCENARIO_EPISODES: int = 20
"""Episodes a room plays in one scenario before it takes the next card."""

SwitchValue = Literal["on", "off", "either"]

_DECK_STREAM: int = 3
"""Keeps the deck's draws apart from the room seeds and the seat draws."""


class ScenarioSpec(BaseModel):
    """The scenarios a run allows: its maps, and for each switch `on`, `off` or
    `either`.

    YAML reads a bare `on` or `off` as a boolean, so true and false are taken as
    `on` and `off`.

    Attributes:
        maps: The maps (None: every map of `GET /api/maps`)
        sudden_death: Whether lava rises in every episode
    """

    model_config = ConfigDict(frozen=True, extra="forbid")

    maps: list[str] | None = Field(None, min_length=1)
    sudden_death: SwitchValue = "either"

    @field_validator(*SWITCHES, mode="before")
    @classmethod
    def _yaml_booleans(cls, value: Any) -> Any:
        """Read YAML's bare on and off (booleans) as `on` and `off`."""
        if value is True:
            return "on"
        if value is False:
            return "off"
        return value

    @model_validator(mode="after")
    def _check_maps(self) -> ScenarioSpec:
        if self.maps is not None:
            check_names("maps", self.maps, MAP_TYPES, "a map")
        return self

    def without_sudden_death(self) -> ScenarioSpec:
        """The same scenarios with sudden death off, for rooms whose players
        respawn."""
        return self.model_copy(update={"sudden_death": "off"})


@dataclass(frozen=True)
class Scenario:
    """A map plus the switches a room is created with."""

    map_type: str
    sudden_death: bool

    @classmethod
    def from_room_settings(cls, settings: RoomSettings, map_type: str) -> Scenario:
        """The scenario of a room created with fixed room settings on a map."""
        return cls(map_type, settings.sudden_death)

    def as_info(self) -> dict[str, Any]:
        """The scenario as an episode's info holds it: the map and the switches."""
        return {"map": self.map_type, **{s: getattr(self, s) for s in SWITCHES}}

    @classmethod
    def from_info(cls, info: Mapping[str, Any]) -> Scenario:
        """The scenario an episode's info holds, as `as_info` writes it."""
        return cls(info["map"], *(bool(info[s]) for s in SWITCHES))


class ScenarioSettings(BaseModel):
    """What a run's rooms draw their scenarios from: a `ScenarioSpec`, and the
    lava delay of every scenario that has sudden death.

    Attributes:
        spec: The scenarios the run allows
        lava_delay_sec: Seconds after each reset at which the lava begins to rise
            (None: the server's 40); needs sudden_death on or either
    """

    model_config = ConfigDict(frozen=True, extra="forbid")

    spec: ScenarioSpec = Field(default_factory=ScenarioSpec)
    lava_delay_sec: int | None = Field(None, ge=0, le=MAX_LAVA_DELAY_SEC)

    @model_validator(mode="after")
    def _check_settings(self) -> ScenarioSettings:
        """Check that the lava delay has sudden death to apply to."""
        if self.lava_delay_sec is not None and self.spec.sudden_death == "off":
            raise ValueError("lava_delay_sec needs scenarios.sudden_death on or either")
        return self

    def room_settings(self, scenario: Scenario) -> RoomSettings:
        """The room settings of one scenario: its map and switches, with the lava
        delay where it has sudden death."""
        return RoomSettings(
            map_type=scenario.map_type,
            sudden_death=scenario.sudden_death,
            lava_delay_sec=self.lava_delay_sec if scenario.sudden_death else None,
        )


def _values(switch: SwitchValue) -> tuple[bool, ...]:
    return {"on": (True,), "off": (False,), "either": (True, False)}[switch]


def build_scenarios(
    spec: ScenarioSpec, server_maps: Collection[str]
) -> dict[str, list[Scenario]]:
    """Every scenario the spec allows, by map, in sorted map order.

    Args:
        spec: The scenarios the run allows
        server_maps: The maps the server has, by map type

    Raises:
        ValueError: If the spec names a map the server does not have, or there are
            no maps
    """
    maps = sorted(spec.maps if spec.maps is not None else server_maps)
    if not maps:
        raise ValueError("No maps to draw scenarios from")
    unknown = [m for m in maps if m not in server_maps]
    if unknown:
        raise ValueError(
            f"scenarios.maps: {', '.join(unknown)} not among the server's maps "
            f"({', '.join(sorted(server_maps))})"
        )
    options = [_values(getattr(spec, switch)) for switch in SWITCHES]
    return {
        map_type: [
            Scenario(map_type, *switches) for switches in itertools.product(*options)
        ]
        for map_type in maps
    }


class ScenarioDeck:
    """Deals scenarios in rounds of one card per map, each map from its own pile.

    Each round deals every map once, in a shuffled order. A map's pile holds each
    of its scenarios once, in a shuffled order; it is dealt without replacement
    and reshuffled when empty. The order depends only on the seed.
    """

    def __init__(self, scenarios: Mapping[str, Sequence[Scenario]], seed: int) -> None:
        """Create the deck.

        Args:
            scenarios: The scenarios of each map, as `build_scenarios` gives them
            seed: The deck's seed (the env's run seed)

        Raises:
            ValueError: If there are no maps or a map has no scenarios
        """
        if not scenarios or not all(scenarios.values()):
            raise ValueError("A scenario deck needs at least one scenario per map")
        self._scenarios = {m: list(s) for m, s in scenarios.items()}
        self._maps = list(self._scenarios)
        self._rng = np.random.default_rng([seed, _DECK_STREAM])
        self._round: list[str] = []
        self._piles: dict[str, list[Scenario]] = {m: [] for m in self._maps}

    def reseeded(self, seed: int) -> ScenarioDeck:
        """A deck of the same scenarios, dealt from its start in another seed's
        order."""
        return ScenarioDeck(self._scenarios, seed)

    @property
    def size(self) -> int:
        """The number of distinct scenarios."""
        return sum(len(s) for s in self._scenarios.values())

    def deal(self) -> Scenario:
        """The next card."""
        if not self._round:
            order = self._rng.permutation(len(self._maps))
            self._round = [self._maps[i] for i in reversed(order)]
        map_type = self._round.pop()
        pile = self._piles[map_type]
        if not pile:
            scenarios = self._scenarios[map_type]
            order = self._rng.permutation(len(scenarios))
            pile.extend(scenarios[i] for i in reversed(order))
        return pile.pop()
