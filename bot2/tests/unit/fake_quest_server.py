"""`FakeTrainingServer` with rooms of the quest: heroes, the arena's enemies and walls."""

from collections import defaultdict
from typing import Any

from tests.unit.fake_training_server import (
    ROOM_HEIGHT,
    ROOM_WIDTH,
    FakeTrainingServer,
    _FakeRoom,
)

BRUTE, ARCHER, SKELETON = "enemy-24-20", "enemy-24-9", "enemy-25-15"

ENEMIES: dict[str, dict[str, Any]] = {
    BRUTE: {"kind": "brute", "x": 490.0, "y": 410.0, "rad": 22.0, "mh": 300},
    ARCHER: {"kind": "archer", "x": 490.0, "y": 190.0, "rad": 14.0, "mh": 75},
    SKELETON: {"kind": "skeleton", "x": 510.0, "y": 310.0, "rad": 14.0, "mh": 150},
}
"""The enemies of the real server's arena, by ID."""

WALL_PX = 20.0


def actor_state(object_type: str, actor_id: str, **fields: Any) -> dict[str, Any]:
    """An actor's state as the server serialises it."""
    health = fields.get("mh", 100)
    state = {
        "id": actor_id,
        "objectType": object_type,
        "name": fields.get("kind", "Hero").title(),
        "x": 200.0,
        "y": 300.0,
        "dx": 0.0,
        "dy": 0.0,
        "dir": 0.0,
        "rad": 14.0,
        "h": health,
        "mh": health,
        "dead": False,
        "sw": "",
        "act": "",
        "fac": "heroes" if object_type == "hero" else "monsters",
    }
    if object_type == "enemy":
        state["eng"] = False
        state["ctl"] = False
    else:
        state |= {"st": 100, "mst": 100}
    return state | fields


def wall_state(
    wall_id: str, x: float, y: float, width: float, height: float
) -> dict[str, Any]:
    """A wall's state as the server serialises it."""
    corners = [(x, y), (x + width, y), (x + width, y + height), (x, y + height)]
    return {
        "id": wall_id,
        "objectType": "block",
        "pts": [{"X": px, "Y": py} for px, py in corners],
    }


ARENA_WALLS: dict[str, dict[str, Any]] = {
    "wall-top": wall_state("wall-top", 0, 0, ROOM_WIDTH, WALL_PX),
    "wall-bottom": wall_state(
        "wall-bottom", 0, ROOM_HEIGHT - WALL_PX, ROOM_WIDTH, WALL_PX
    ),
    "wall-left": wall_state("wall-left", 0, 0, WALL_PX, ROOM_HEIGHT),
    "wall-right": wall_state(
        "wall-right", ROOM_WIDTH - WALL_PX, 0, WALL_PX, ROOM_HEIGHT
    ),
}


class FakeQuestServer(FakeTrainingServer):
    """Rooms whose players are heroes, with the arena's enemies.

    Nobody moves or strikes by itself: a test scripts what happens.

    Attributes:
        actors: Room index -> state fields of an actor, by its ID, in every result
        stats: Room index -> statistics of an actor, by its ID, in every result but
            that of a reset, which starts them again
        left_out: IDs of actors that no step reports a state of
        left_out_of_stats: IDs of actors that no step reports statistics of
    """

    game = "quest"

    def __init__(self) -> None:
        super().__init__()
        self.actors: defaultdict[int, dict[str, dict[str, Any]]] = defaultdict(dict)
        self.stats: defaultdict[int, dict[str, dict[str, int]]] = defaultdict(dict)
        self.left_out: set[str] = set()
        self.left_out_of_stats: set[str] = set()

    def hero_ids(self, room_index: int) -> list[str]:
        """The room's heroes, in the order they joined."""
        room = self.rooms[room_index]
        return [room.agent_id, room.opponent_id, *room.extra_opponent_ids]

    def kill_actor(self, room_index: int, actor_id: str) -> None:
        """Report an actor dead from the next step on, until the reset."""
        self.actors[room_index].setdefault(actor_id, {}).update(dead=True, h=0)
        self.stats[room_index].setdefault(actor_id, {})["deaths"] = 1

    @staticmethod
    def _invalid_entry(
        room: _FakeRoom, entry: dict[str, Any]
    ) -> tuple[str, str] | None:
        """As the base's, but the inputs may be for enemies too."""
        actions = entry.get("actions", {})
        others = {
            actor: events for actor, events in actions.items() if actor not in ENEMIES
        }
        if len(others) < len(actions):
            entry = {**entry, "actions": others}
        return FakeTrainingServer._invalid_entry(room, entry)

    @staticmethod
    def _apply_event(room: _FakeRoom, player_id: str, event: dict[str, Any]) -> None:
        """Nobody moves."""

    def _result(self, room: _FakeRoom, include_map: bool, index: int) -> dict[str, Any]:
        if include_map:
            self.actors[index] = {}
            self.stats[index] = {}
        ours = self.actors[index]
        heroes = self.hero_ids(index)
        states = {
            hero: actor_state(
                "hero", hero, **{"y": 270.0 + 60 * i, **ours.get(hero, {})}
            )
            for i, hero in enumerate(heroes)
        }
        for enemy, fields in ENEMIES.items():
            states[enemy] = actor_state("enemy", enemy, **fields | ours.get(enemy, {}))
        stats = {
            actor: {
                "kills": 0,
                "deaths": 0,
                "damage": 0,
                **self.stats[index].get(actor, {}),
            }
            for actor in states
        }
        if include_map:
            states |= ARENA_WALLS
        else:
            states = {i: s for i, s in states.items() if i not in self.left_out}
            stats = {i: s for i, s in stats.items() if i not in self.left_out_of_stats}
        states.update(self.extra_objects[index])
        return {
            "roomId": room.room_id,
            "simTimeMs": room.sim_time_ms,
            "objectStates": dict(sorted(states.items())),
            "playerStats": stats,
            "roomState": {},
        }
