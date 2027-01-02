"""The kinds of actors of the quest, and their numbers.

`kinds.json` and `items.json` are copies of the server's files in `backend/pkg/quest/`,
since the bot2 package is installed without the backend. A test compares them, so copy
the server's files here when they change.
"""

from __future__ import annotations

import json
from collections.abc import Sequence
from dataclasses import dataclass
from importlib.resources import files
from typing import Any


@dataclass(frozen=True)
class Attack:
    """An attack of a kind, as the server's `Attack` has it; what its mechanic does not
    use is 0. `start_px`, `keep_away_px` and `min_start_px` are how the server's script uses
    it."""

    mechanic: str
    damage: int
    windup_ms: int
    recovery_ms: int
    reach_px: float = 0.0
    half_arc_rad: float = 0.0
    bolt_radius_px: float = 0.0
    bolt_speed_px_per_sec: float = 0.0
    bolt_range_px: float = 0.0
    charge_speed_px_per_sec: float = 0.0
    charge_ms: int = 0
    start_px: float = 0.0
    keep_away_px: float = 0.0
    min_start_px: float = 0.0


@dataclass(frozen=True)
class Kind:
    """What the actors of a kind have in common, as the server's `Kind` has it. The
    attack of the hero is that of the sword, which it has without an item. No inputs
    control an enemy of a `script_only` kind, so it can neither learn nor have a model.
    Such a kind can have several `attacks`, of which `attack` is the first; any other kind
    has one."""

    kind: str
    name: str
    max_health: int
    radius_px: float
    speed_px_per_sec: float
    attack: Attack
    script_only: bool = False
    attacks: tuple[Attack, ...] = ()

    def attack_with(self, mechanic: str) -> Attack:
        """The attack that an enemy of the kind is in, given the mechanic that its state
        names, which is empty for a kind with one attack."""
        for attack in self.attacks:
            if attack.mechanic == mechanic:
                return attack
        return self.attack


_ATTACK_FIELDS = {
    "mechanic": "mechanic",
    "damage": "damage",
    "windupMs": "windup_ms",
    "recoveryMs": "recovery_ms",
    "reachPx": "reach_px",
    "halfArcRad": "half_arc_rad",
    "boltRadiusPx": "bolt_radius_px",
    "boltSpeedPxPerSec": "bolt_speed_px_per_sec",
    "boltRangePx": "bolt_range_px",
    "chargeSpeedPxPerSec": "charge_speed_px_per_sec",
    "chargeMs": "charge_ms",
    "startPx": "start_px",
    "keepAwayPx": "keep_away_px",
    "minStartPx": "min_start_px",
}


def _parse(entry: dict[str, Any], *entries: dict[str, Any]) -> Kind:
    attacks = tuple(
        Attack(**{_ATTACK_FIELDS[key]: value for key, value in attack.items()})
        for attack in entries
    )
    return Kind(
        kind=entry["kind"],
        name=entry["name"],
        max_health=entry["maxHealth"],
        radius_px=entry["radiusPx"],
        speed_px_per_sec=entry["speedPxPerSec"],
        attack=attacks[0],
        script_only=entry.get("scriptOnly", False),
        attacks=attacks,
    )


def _read(name: str) -> dict[str, Any]:
    data: dict[str, Any] = json.loads(
        files("bot.game.quest").joinpath(name).read_text("utf-8")
    )
    return data


def _default_attack(items: dict[str, Any]) -> dict[str, Any]:
    """The attack of the weapon that a hero has without an item, with the mean of its damage."""
    [weapon] = [w for w in items["weapons"] if w["weapon"] == items["defaultWeapon"]]
    of_set = items["attackSets"][weapon["attackSet"]]["primary"]
    damage = round((weapon["damage"]["min"] + weapon["damage"]["max"]) / 2)
    return {**of_set, **weapon.get("primary", {}), "damage": damage}


_KINDS = _read("kinds.json")

HERO: Kind = _parse(_KINDS["hero"], _default_attack(_read("items.json")))

ENEMY_KINDS: dict[str, Kind] = {
    e["kind"]: _parse(e, *(e.get("attacks") or [e["attack"]]))
    for e in _KINDS["enemies"]
}
"""The kinds of enemies by ID, in the order of the file."""


LEARNABLE_KINDS: tuple[str, ...] = tuple(
    name for name, kind in ENEMY_KINDS.items() if not kind.script_only
)
"""The kinds that a model can play, in the order of the file: all but those that only
follow a script."""


def check_enemy_kinds(kinds: Sequence[str] | None) -> tuple[str, ...]:
    """The kinds a config names, in the order of the file; None is every kind that a
    model can play.

    Raises:
        ValueError: If the list is empty, or a kind is unknown, only follows a script or is
            named twice
    """
    if kinds is None:
        return LEARNABLE_KINDS
    known = ", ".join(LEARNABLE_KINDS)
    if isinstance(kinds, str) or not kinds:
        raise ValueError(
            f"enemy_kinds must list at least one kind of enemy, got {kinds!r}; "
            f"known: {known}"
        )
    for kind in kinds:
        if kind not in ENEMY_KINDS:
            raise ValueError(
                f"enemy_kinds: {kind!r} is not a kind of enemy; known: {known}"
            )
        if ENEMY_KINDS[kind].script_only:
            raise ValueError(
                f"enemy_kinds: {kind!r} only follows a script and cannot learn; "
                f"known: {known}"
            )
    if len(set(kinds)) != len(kinds):
        raise ValueError(f"enemy_kinds lists a kind twice: {', '.join(kinds)}")
    return tuple(kind for kind in ENEMY_KINDS if kind in kinds)
