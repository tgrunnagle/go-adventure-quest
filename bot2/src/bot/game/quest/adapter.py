"""The quest's `GameAdapter`: the learner is an enemy that the map brings, and the
players are the party of heroes that it fights."""

from __future__ import annotations

from collections.abc import Mapping, Sequence
from typing import Any

import numpy as np

from bot.game.quest.controls import (
    QUEST_CONTROL_DIMS,
    QuestControls,
    control_events,
)
from bot.game.quest.kinds import check_enemy_kinds
from bot.game.quest.observation import (
    QUEST_FEATURES,
    QuestObserver,
)
from bot.game.quest.scoring import QuestMatch, QuestRewardConfig
from bot.game.quest.state import (
    ENEMY_TYPE,
    HERO_TYPE,
    QuestState,
    parse_quest_state,
)

MAX_DECISION_TICKS: int = 20
"""The longest decision interval, 400 ms: the server gives an enemy back to its script
500 ms after its last input (`controlFor` in `backend/pkg/quest/constants.go`)."""


class Quest:
    """The quest as a `GameAdapter` that draws its learner (`DrawsLearner`).

    Attributes:
        enemy_kinds: The kinds of enemies that learn
    """

    name = "quest"
    action_dims = QUEST_CONTROL_DIMS
    observation_size = QUEST_FEATURES
    required_stats = ("kills", "deaths", "damage")
    max_decision_ticks = MAX_DECISION_TICKS

    def __init__(self, enemy_kinds: Sequence[str] | None = None) -> None:
        """Args: the kinds of enemies that learn, every one that can if None.

        Raises:
            ValueError: If the list is empty or names an unknown kind
        """
        self.enemy_kinds = check_enemy_kinds(enemy_kinds)

    def new_observer(self, config: Any | None = None) -> QuestObserver:
        if config is not None:
            raise ValueError("The quest's observation has no settings: give no config")
        return QuestObserver()

    def new_match(
        self,
        reward_config: QuestRewardConfig | None,
        termination_config: Any | None,
        *,
        opponents: int,
        teammate: bool,
        max_episode_steps: int,
    ) -> QuestMatch:
        """The one match of the quest: a life of the learner against the party.

        Raises:
            ValueError: If a termination_config or a teammate is given
        """
        if termination_config is not None:
            raise ValueError("The quest has one match: give no termination_config")
        if teammate:
            raise ValueError("The quest has no teams of players: give no teammate")
        return QuestMatch(reward_config or QuestRewardConfig(), max_episode_steps)

    def player_ids(self, objects: Mapping[str, Any]) -> list[str]:
        return _ids_of_type(objects, HERO_TYPE)

    def other_actor_ids(self, objects: Mapping[str, Any]) -> list[str]:
        return _ids_of_type(objects, ENEMY_TYPE)

    def draw_learner(self, state: QuestState, rng: np.random.Generator) -> str:
        """An enemy of one of the kinds that learn. Each kind that the map has is as
        likely, and so is each enemy of the kind drawn.

        Raises:
            ValueError: If the map has no enemy of these kinds
        """
        by_kind = {
            kind: [i for i, enemy in state.enemies.items() if enemy.kind == kind]
            for kind in self.enemy_kinds
        }
        present = [ids for ids in by_kind.values() if ids]
        if not present:
            raise ValueError(
                f"the map has no enemy of the kinds that learn: "
                f"{', '.join(self.enemy_kinds)}"
            )
        ids = present[int(rng.integers(len(present)))]
        return ids[int(rng.integers(len(ids)))]

    def parse_state(
        self,
        objects: Mapping[str, Any],
        player_ids: Sequence[str],
        previous: QuestState | None,
        canvas_size: tuple[int, int],
    ) -> QuestState:
        return parse_quest_state(objects, player_ids, previous, canvas_size)

    def team(self, state: QuestState, player_id: str) -> int | None:
        return None

    def no_controls(self) -> QuestControls:
        return QuestControls()

    def controls_from_action(self, action: Sequence[int]) -> QuestControls:
        return QuestControls.from_action(action)

    def map_controls(
        self,
        previous: QuestControls,
        wanted: QuestControls,
        state: QuestState,
        player_id: str,
        now_ms: float,
    ) -> list[dict[str, Any]]:
        """Every input of the wanted controls, whatever is held already."""
        return control_events(wanted)

    def controls_in_effect(
        self, wanted: QuestControls, state: QuestState, player_id: str
    ) -> QuestControls:
        return wanted

    def controls_after_death(self, in_effect: QuestControls) -> QuestControls:
        return self.no_controls()

    def event_to_json(self, event: dict[str, Any]) -> dict[str, Any]:
        return event


def _ids_of_type(objects: Mapping[str, Any], object_type: str) -> list[str]:
    return [
        object_id
        for object_id, state in objects.items()
        if state["objectType"] == object_type
    ]
