"""What a learning enemy of the quest observes.

Everything is seen from the enemy: places are offsets from it. The enemy itself is
described by what it can do, its attack mechanic and its numbers, and never by the name
of its kind. So one policy can play several kinds, and a new kind with a known mechanic
can use a policy that exists, unless it is script-only.

The parts, in order (`QUEST_FEATURES` counts them):

- itself: its mechanic (one of 8 places, of which 3 are used), its numbers, its health,
  whether it is engaged, the part of its attack, where it looks, its velocity
- the nearest living heroes, also those behind a wall: offset, distance, health,
  velocity, where it looks, the part of its attack, whether no wall is between
- the nearest living allies: offset, distance, health, velocity, whether engaged, the
  part of its attack
- the nearest bolts: offset, distance, velocity, radius
- the walls: how far away one is in each of 16 directions

Each value is scaled to about [-1, 1] and clipped there. An empty place is all 0.
"""

from __future__ import annotations

import math
from collections.abc import Iterable, Mapping
from typing import TypeVar

import numpy as np
from gymnasium import spaces
from numpy.typing import NDArray

from bot.game.quest.controls import QuestControls
from bot.game.quest.kinds import ENEMY_KINDS, Kind
from bot.game.quest.state import ActorState, BoltState, QuestState

MECHANICS: tuple[str, ...] = ("sweep", "shot", "charge")
"""The attack mechanics, by their place in the observation. Append only: a trained model
knows them by their place."""

MECHANIC_PLACES: int = 8

SWINGS: tuple[str, ...] = ("windup", "strike", "recovery")

HERO_SLOTS: int = 4
ALLY_SLOTS: int = 3
BOLT_SLOTS: int = 4
WALL_RAYS: int = 16

RANGE_PX: float = 400.0
"""The offset that counts as 1."""
WALL_RANGE_PX: float = 200.0
"""How far a wall is looked for."""
WALL_STEP_PX: float = 5.0
SPEED_PX_PER_SEC: float = 500.0

NUMBERS: int = 13
SELF_FEATURES: int = MECHANIC_PLACES + NUMBERS + 2 + len(SWINGS) + 4
HERO_FEATURES: int = 13
ALLY_FEATURES: int = 11
BOLT_FEATURES: int = 7
QUEST_FEATURES: int = (
    SELF_FEATURES
    + HERO_SLOTS * HERO_FEATURES
    + ALLY_SLOTS * ALLY_FEATURES
    + BOLT_SLOTS * BOLT_FEATURES
    + WALL_RAYS
)

_ANGLES = np.arange(WALL_RAYS) * 2 * math.pi / WALL_RAYS
_STEPS = np.arange(WALL_STEP_PX, WALL_RANGE_PX + 1, WALL_STEP_PX)
_RAYS_X = np.outer(np.cos(_ANGLES), _STEPS)
_RAYS_Y = np.outer(np.sin(_ANGLES), _STEPS)


def _swing(swing: str) -> list[float]:
    return [float(swing == part) for part in SWINGS]


def _describe(kind: Kind) -> list[float]:
    """A kind's mechanic and numbers. Those that only the server's script uses, how near
    it goes, are left out: a policy decides that itself."""
    attack = kind.attack
    mechanic = [0.0] * MECHANIC_PLACES
    mechanic[MECHANICS.index(attack.mechanic)] = 1.0
    return [
        *mechanic,
        kind.max_health / 300,
        kind.radius_px / 30,
        kind.speed_px_per_sec / 200,
        attack.damage / 50,
        attack.windup_ms / 1000,
        attack.recovery_ms / 1500,
        attack.reach_px / 100,
        attack.half_arc_rad / math.pi,
        attack.bolt_radius_px / 20,
        attack.bolt_speed_px_per_sec / SPEED_PX_PER_SEC,
        attack.bolt_range_px / RANGE_PX,
        attack.charge_speed_px_per_sec / SPEED_PX_PER_SEC,
        attack.charge_ms / 1000,
    ]


_Placed = TypeVar("_Placed", ActorState, BoltState)


def _nearest(me: ActorState, others: Iterable[_Placed], count: int) -> list[_Placed]:
    """The nearest of the others. Of two as near, the first one: the heroes come in the
    order they joined, so that their random IDs decide nothing."""
    return sorted(others, key=lambda o: math.hypot(o.x - me.x, o.y - me.y))[:count]


def _offset(me: ActorState, other: ActorState | BoltState) -> list[float]:
    x, y = other.x - me.x, other.y - me.y
    return [x / RANGE_PX, y / RANGE_PX, math.hypot(x, y) / RANGE_PX]


def _velocity(actor: ActorState | BoltState) -> list[float]:
    return [actor.dx / SPEED_PX_PER_SEC, actor.dy / SPEED_PX_PER_SEC]


def _pad(slots: list[list[float]], count: int, features: int) -> list[float]:
    values = [value for slot in slots for value in slot]
    return values + [0.0] * (count * features - len(values))


class QuestObserver:
    """Builds the observation of an enemy.

    Args:
        kinds: The kinds of enemies by ID
    """

    def __init__(self, kinds: Mapping[str, Kind] = ENEMY_KINDS) -> None:
        self._described = {name: _describe(kind) for name, kind in kinds.items()}

    def observation_space(self) -> spaces.Box:
        return spaces.Box(-1.0, 1.0, (QUEST_FEATURES,), np.float32)

    def build(
        self,
        state: QuestState,
        player_id: str,
        now_ms: float,
        previous_controls: QuestControls | None = None,
    ) -> NDArray[np.float32]:
        """The observation of one enemy. Neither the time nor the controls are in it."""
        me = state.enemies[player_id]
        heroes = _nearest(
            me, (h for h in state.heroes.values() if not h.dead), HERO_SLOTS
        )
        allies = _nearest(
            me,
            (e for i, e in state.enemies.items() if i != player_id and not e.dead),
            ALLY_SLOTS,
        )
        values = [
            *self._described[me.kind],
            me.health / me.max_health,
            float(me.engaged),
            *_swing(me.swing),
            math.cos(me.direction),
            math.sin(me.direction),
            *_velocity(me),
            *_pad(
                [
                    [
                        1.0,
                        *_offset(me, hero),
                        hero.health / hero.max_health,
                        *_velocity(hero),
                        math.cos(hero.direction),
                        math.sin(hero.direction),
                        *_swing(hero.swing),
                        float(state.walls.is_free(me.x, me.y, hero.x, hero.y)),
                    ]
                    for hero in heroes
                ],
                HERO_SLOTS,
                HERO_FEATURES,
            ),
            *_pad(
                [
                    [
                        1.0,
                        *_offset(me, ally),
                        ally.health / ally.max_health,
                        *_velocity(ally),
                        float(ally.engaged),
                        *_swing(ally.swing),
                    ]
                    for ally in allies
                ],
                ALLY_SLOTS,
                ALLY_FEATURES,
            ),
            *_pad(
                [
                    [1.0, *_offset(me, bolt), *_velocity(bolt), bolt.radius / 20]
                    for bolt in _nearest(me, state.bolts, BOLT_SLOTS)
                ],
                BOLT_SLOTS,
                BOLT_FEATURES,
            ),
        ]
        solid = state.walls.solid(me.x + _RAYS_X, me.y + _RAYS_Y)
        first = np.where(solid.any(axis=1), solid.argmax(axis=1), len(_STEPS))
        return np.clip(np.concatenate([values, first / len(_STEPS)]), -1.0, 1.0).astype(
            np.float32
        )
