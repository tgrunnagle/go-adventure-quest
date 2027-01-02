"""Scenarios and the scenario deck: the maps a run's rooms draw.

A **scenario** is what a room is created with: a map. A run's `ScenarioSpec` lists the
maps it allows.

The **scenario deck** deals the scenarios a run allows in a shuffled order that
gives each map an equal share: it deals maps in rounds of one card per map, in a
new shuffled order each round, and each map has its own pile of its scenarios,
dealt without replacement and reshuffled when empty.

Nothing here talks to the server: the env passes the server's maps in.
"""

from __future__ import annotations

from collections.abc import Collection, Mapping, Sequence
from dataclasses import dataclass
from typing import Any

import numpy as np
from pydantic import BaseModel, ConfigDict, Field, model_validator

from bot.models.room_settings import check_names

MAP_TYPES: tuple[str, ...] = ("arena", "crypt", "moor", "parish", "ruins", "vale")
"""Every shipped map of the quest, as `mapType` names it: the files of the backend's
`backend/pkg/quest/maps/`. A test compares the two, so a map added there fails until it is
added here."""

DEFAULT_SCENARIO_EPISODES: int = 20
"""Episodes a room plays in one scenario before it takes the next card."""

_DECK_STREAM: int = 3
"""Keeps the deck's draws apart from the room seeds and the seat draws."""


class ScenarioSpec(BaseModel):
    """The scenarios a run allows: its maps.

    Attributes:
        maps: The maps (None: every map of `GET /api/maps`)
    """

    model_config = ConfigDict(frozen=True, extra="forbid")

    maps: list[str] | None = Field(None, min_length=1)

    @model_validator(mode="after")
    def _check_maps(self) -> ScenarioSpec:
        if self.maps is not None:
            check_names("maps", self.maps, MAP_TYPES, "a map")
        return self


@dataclass(frozen=True)
class Scenario:
    """What a room is created with: its map."""

    map_type: str

    def as_info(self) -> dict[str, Any]:
        """The scenario as an episode's info holds it."""
        return {"map": self.map_type}

    @classmethod
    def from_info(cls, info: Mapping[str, Any]) -> Scenario:
        """The scenario an episode's info holds, as `as_info` writes it."""
        return cls(info["map"])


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
    return {map_type: [Scenario(map_type)] for map_type in maps}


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
