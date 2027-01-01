"""A room of the quest, from the object states of a training step."""

from __future__ import annotations

import math
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from typing import Any

import numpy as np
from numpy.typing import NDArray

HERO_TYPE = "hero"
HERO_FACTION = "heroes"
ENEMY_TYPE = "enemy"

SIGHT_STEP_PX = 4.0
"""How far apart the points are at which a line of sight or walk is looked at."""

Box = tuple[float, float, float, float]
"""A rectangle as (left, top, right, bottom)."""


class QuestStateError(ValueError):
    """A step result does not describe a room of the quest."""


@dataclass(frozen=True, slots=True)
class ActorState:
    """A hero or an enemy. `kind` is empty and `engaged` False for a hero; `swing` is
    the part of its attack: `windup`, `strike`, `recovery` or empty. `attack` is the
    mechanic of that attack for an enemy of a kind with several, and else empty."""

    actor_id: str
    kind: str
    x: float
    y: float
    dx: float
    dy: float
    direction: float
    radius: float
    health: float
    max_health: float
    dead: bool
    swing: str
    engaged: bool
    attack: str = ""

    def distance_to(self, other: ActorState) -> float:
        return math.hypot(other.x - self.x, other.y - self.y)


@dataclass(frozen=True, slots=True)
class BoltState:
    """A bolt of an enemy in flight."""

    x: float
    y: float
    dx: float
    dy: float
    radius: float


class Walls:
    """The walls of a map, one flag per pixel. What is off the map is a wall."""

    def __init__(
        self,
        blocks: Sequence[Box],
        width: int,
        height: int,
    ) -> None:
        """Args: what is a wall, and the map's size in px."""
        self._solid: NDArray[np.bool_] = np.zeros(
            (height + 2, width + 2), dtype=np.bool_
        )
        self._solid[[0, -1], :] = True
        self._solid[:, [0, -1]] = True
        for left, top, right, bottom in blocks:
            self._solid[
                math.floor(top) + 1 : math.ceil(bottom) + 1,
                math.floor(left) + 1 : math.ceil(right) + 1,
            ] = True

    def solid(
        self, x: NDArray[np.float64], y: NDArray[np.float64]
    ) -> NDArray[np.bool_]:
        """Whether there is a wall at each of the points."""
        height, width = self._solid.shape
        column = np.clip(np.floor(x).astype(np.int64) + 1, 0, width - 1)
        row = np.clip(np.floor(y).astype(np.int64) + 1, 0, height - 1)
        return self._solid[row, column]

    def is_free(
        self, x: float, y: float, to_x: float, to_y: float, radius: float = 0.0
    ) -> bool:
        """Whether no wall is on the straight way between two points, for something as
        wide as `radius` to both sides."""
        length = math.hypot(to_x - x, to_y - y)
        along = np.linspace(0.0, 1.0, int(length / SIGHT_STEP_PX) + 2)
        side_x, side_y = (
            (-(to_y - y) / length * radius, (to_x - x) / length * radius)
            if length
            else (0.0, 0.0)
        )
        sides = np.array([[-1.0], [0.0], [1.0]]) if radius else np.array([[0.0]])
        return not self.solid(
            x + along * (to_x - x) + sides * side_x,
            y + along * (to_y - y) + sides * side_y,
        ).any()


@dataclass(frozen=True, slots=True)
class QuestState:
    """The state of a room: its heroes in the order they joined, its enemies by ID, the
    bolts of enemies in flight and the walls, which are the blocks of the map and the
    gates that are closed."""

    heroes: dict[str, ActorState]
    enemies: dict[str, ActorState]
    bolts: tuple[BoltState, ...]
    walls: Walls
    blocks: tuple[Box, ...]
    closed_gates: tuple[Box, ...]

    def actor(self, actor_id: str) -> ActorState:
        hero = self.heroes.get(actor_id)
        return self.enemies[actor_id] if hero is None else hero


def _actor(actor_id: str, state: Mapping[str, Any]) -> ActorState:
    is_enemy = state["objectType"] == ENEMY_TYPE
    return ActorState(
        actor_id=actor_id,
        kind=state["kind"] if is_enemy else "",
        x=state["x"],
        y=state["y"],
        dx=state["dx"],
        dy=state["dy"],
        direction=state["dir"],
        radius=state["rad"],
        health=state["h"],
        max_health=state["mh"],
        dead=state["dead"],
        swing=state["sw"],
        engaged=state["eng"] if is_enemy else False,
        attack=state.get("atk", "") if is_enemy else "",
    )


def _box(state: Mapping[str, Any]) -> Box:
    """What the points of a block or a gate are the corners of."""
    xs = [point["X"] for point in state["pts"]]
    ys = [point["Y"] for point in state["pts"]]
    return (min(xs), min(ys), max(xs), max(ys))


def _map_size(blocks: Sequence[Box], canvas_size: tuple[int, int]) -> tuple[int, int]:
    """The size of a map in px: as far as its blocks go, which are all around it. The
    server reports only the screen's size, and a map can be larger than the screen."""
    width, height = canvas_size
    return (
        max([width, *(math.ceil(right) for _, _, right, _ in blocks)]),
        max([height, *(math.ceil(bottom) for *_, bottom in blocks)]),
    )


def parse_quest_state(
    objects: Mapping[str, Any],
    player_ids: Sequence[str],
    previous: QuestState | None,
    canvas_size: tuple[int, int],
) -> QuestState:
    """The state of a room (see `GameAdapter.parse_state`). Items and the bolts of heroes
    are left out: the models were trained without them. The blocks never change, so those
    of `previous` count, and `objects` need not have them then.

    Raises:
        QuestStateError: If an object lacks what the server reports of it now
    """
    enemies: dict[str, ActorState] = {}
    bolts: list[BoltState] = []
    blocks: list[Box] = []
    gates: list[Box] = []
    try:
        for object_id, state in objects.items():
            match state["objectType"]:
                case "enemy":
                    enemies[object_id] = _actor(object_id, state)
                case "bolt" if state["fac"] != HERO_FACTION:
                    bolts.append(
                        BoltState(
                            state["x"],
                            state["y"],
                            state["dx"],
                            state["dy"],
                            state["rad"],
                        )
                    )
                case "block" if previous is None:
                    blocks.append(_box(state))
                case "gate" if not state["open"]:
                    gates.append(_box(state))
        heroes = {p: _actor(p, objects[p]) for p in player_ids}
    except KeyError as e:
        raise QuestStateError(
            f"a step result of the quest has an object without {e}: the game server "
            "predates it; rebuild it from this checkout"
        ) from e
    all_blocks = previous.blocks if previous else tuple(blocks)
    closed = tuple(gates)
    # They are made anew only when a gate has opened or closed, as that takes a while
    walls = (
        previous.walls
        if previous and previous.closed_gates == closed
        else Walls([*all_blocks, *closed], *_map_size(all_blocks, canvas_size))
    )
    return QuestState(heroes, enemies, tuple(bolts), walls, all_blocks, closed)
