"""The controls of an actor of the quest: where it walks, where it looks, whether it
attacks.

Each decision of the learner sends the state of all walking keys and the direction, not
what changed. So it does not depend on what the server held before, which is what keeps
an enemy right that has followed its script for a while, and it keeps the enemy under
control: the server gives an enemy back to its script 500 ms after its last input.
"""

from __future__ import annotations

import math
from collections.abc import Sequence
from typing import Any, NamedTuple

WALK_KEYS: tuple[str, ...] = ("", "D", "DS", "S", "AS", "A", "AW", "W", "DW")
"""The keys held for each choice of walking: standing, then the 8 directions clockwise
from +x, 45 degrees apart (y points down)."""

NUM_LOOK_DIRECTIONS: int = 16
"""Directions to look; 0 points along +x and 4 along +y."""

QUEST_CONTROL_DIMS: tuple[int, ...] = (len(WALK_KEYS), NUM_LOOK_DIRECTIONS, 2)

MOVE_KEYS: tuple[str, ...] = ("W", "A", "S", "D")


class QuestControls(NamedTuple):
    """What an actor does: indices of `WALK_KEYS` and of the look directions."""

    walk: int = 0
    look: int = 0
    attack: bool = False

    @classmethod
    def from_action(cls, action: Sequence[int]) -> QuestControls:
        """The controls of an action of the policy.

        Raises:
            ValueError: If the action is not one of `QUEST_CONTROL_DIMS`
        """
        if len(action) != len(QUEST_CONTROL_DIMS) or any(
            not 0 <= int(a) < n
            for a, n in zip(action, QUEST_CONTROL_DIMS, strict=False)
        ):
            raise ValueError(
                f"Action {list(action)} is not one of MultiDiscrete{QUEST_CONTROL_DIMS}"
            )
        walk, look, attack = (int(a) for a in action)
        return cls(walk, look, bool(attack))


def walk_towards(x: float, y: float) -> int:
    """The choice of walking nearest to a direction, or standing for no direction."""
    if x == 0 and y == 0:
        return 0
    return round(math.atan2(y, x) / (math.pi / 4)) % 8 + 1


def key_event(key: str, is_down: bool) -> dict[str, Any]:
    return {"type": "key", "key": key, "isDown": is_down}


def look_event(radians: float) -> dict[str, Any]:
    return {"type": "direction", "direction": radians}


def control_events(controls: QuestControls) -> list[dict[str, Any]]:
    """All the inputs of the controls, as actions of the training step API. The
    direction comes before the attack, which goes where the actor looks."""
    held = WALK_KEYS[controls.walk]
    events = [key_event(key, key in held) for key in MOVE_KEYS]
    events.append(look_event(controls.look * 2 * math.pi / NUM_LOOK_DIRECTIONS))
    if controls.attack:
        events.append(key_event("SPACE", True))
    return events
