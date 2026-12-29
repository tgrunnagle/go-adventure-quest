"""The models that the Bot Service's image contains."""

import json
import sys
from pathlib import Path

import numpy as np
import pytest
import yaml
from gymnasium import spaces

from bot.game.quest import Quest
from bot.service.bot_manager import BotManager
from bot.service.difficulties import (
    BUILT_IN_DIFFICULTY_MAP,
    DIFFICULTY_MAP_FILE,
    load_difficulty_map,
)
from bot.service.enemy_assignment import (
    ASSIGNMENT_FILE,
    ENEMY_REGISTRY_DIR,
    load_enemy_assignment,
)
from bot.training.registry import ModelRegistry
from tests.unit.fixed_spaces_env import OBSERVATION_SIZE, FixedSpacesEnv
from tests.unit.registry_models import add_sb3_model

SHIPPED_MODELS = Path(__file__).parents[3] / "models"
SHIPPED_ENEMY_MODELS = SHIPPED_MODELS / ENEMY_REGISTRY_DIR

RECORDED_ACTIONS = Path(__file__).parent / "fixtures" / "shipped_enemy_actions.json"
"""Observations of enemies in quest rooms, and what the shipped model did."""


def _unusable_models(path: Path) -> set[str]:
    """The models of a registry that the Bot Service leaves out."""
    registry = ModelRegistry(path)
    manager = BotManager(registry=registry, http_url="", ws_url="")
    # A model that is in only one of the index and the directories is incomplete.
    # The index's own IDs too: listing leaves out one with no metadata file.
    index = yaml.safe_load((path / "index.yaml").read_text(encoding="utf-8"))
    models = set(index["models"])
    models |= {model.model_id for model in registry.list_models()}
    models |= {directory.name for directory in path.glob("models/*")}
    return models - {model.model_id for model in manager.list_models()}


class TestShippedModels:
    """Every model in bot2/models/ loads and fits the live game.

    Only the observation's size and the controls' dimensions are compared, not what
    the features mean.
    """

    def test_every_shipped_model_is_usable(self) -> None:
        assert (SHIPPED_MODELS / "index.yaml").is_file()
        assert _unusable_models(SHIPPED_MODELS) == set()

    def test_no_model_for_bot_players_is_shipped(self) -> None:
        """The registry is there and empty, and no difficulty names a model."""
        assert ModelRegistry(SHIPPED_MODELS).list_models() == []
        difficulties = load_difficulty_map(SHIPPED_MODELS / DIFFICULTY_MAP_FILE, [])
        assert difficulties.entries() == dict.fromkeys(("easy", "medium", "hard"))

    def test_model_of_another_observation_is_unusable(self, tmp_path: Path) -> None:
        """A model built for an observation of 282 values is left out."""
        registry = ModelRegistry(tmp_path)
        usable = add_sb3_model(registry)
        old = add_sb3_model(registry, env=FixedSpacesEnv(observation_size=282))
        assert _unusable_models(tmp_path) == {old}
        manager = BotManager(registry=registry, http_url="", ws_url="")
        assert [model.model_id for model in manager.list_models()] == [usable]

    def test_unusable_model_is_found(self, tmp_path: Path) -> None:
        registry = ModelRegistry(tmp_path)
        add_sb3_model(registry)
        other_size = FixedSpacesEnv(observation_size=OBSERVATION_SIZE + 1)
        unusable = add_sb3_model(registry, env=other_size)
        (tmp_path / "models" / "not_in_the_index").mkdir()
        index_path = tmp_path / "index.yaml"
        index_path.write_text(
            index_path.read_text(encoding="utf-8") + "- no_directory\n",
            encoding="utf-8",
        )
        assert _unusable_models(tmp_path) == {
            unusable,
            "not_in_the_index",
            "no_directory",
        }


class TestShippedDifficultyMap:
    """AC1.5 of #489: the difficulty map next to the models, and the built-in one."""

    def test_shipped_map_is_valid_for_the_shipped_models(self) -> None:
        path = SHIPPED_MODELS / "difficulties.yaml"
        # Without the file the manager would use the built-in map
        assert path.is_file()
        BotManager(
            registry=ModelRegistry(SHIPPED_MODELS),
            http_url="",
            ws_url="",
            difficulty_map_path=path,
        )

    def test_built_in_map_names_no_model(self) -> None:
        entries = BUILT_IN_DIFFICULTY_MAP.entries()
        assert entries == {"easy": None, "medium": None, "hard": None}


class TestShippedEnemyModels:
    """The registry in bot2/models/enemies/ and its model assignment."""

    def test_every_kind_has_a_model_that_works(self) -> None:
        """AC4.1: loading refuses a model of another game, or one that does not fit the
        quest's observation and controls."""
        assignment = load_enemy_assignment(SHIPPED_ENEMY_MODELS)

        assert set(assignment) == {"skeleton", "archer", "brute"}
        registry = ModelRegistry(SHIPPED_ENEMY_MODELS)
        for enemy in assignment.values():
            assert enemy.model.observation_space.shape == (Quest.observation_size,)
            assert isinstance(enemy.model.action_space, spaces.MultiDiscrete)
            assert tuple(enemy.model.action_space.nvec) == tuple(Quest.action_dims)
            metadata = registry.get_metadata(enemy.model_id)
            assert metadata.game == "quest"
            damage = [e.play.avg_damage for e in metadata.evaluations if e.play]
            assert max(damage) > 0

    def test_assignment_and_registry_match(self) -> None:
        """No model is in the image that nothing plays, and none is there in part."""
        index = yaml.safe_load(
            (SHIPPED_ENEMY_MODELS / "index.yaml").read_text(encoding="utf-8")
        )
        assignment = yaml.safe_load(
            (SHIPPED_ENEMY_MODELS / ASSIGNMENT_FILE).read_text(encoding="utf-8")
        )
        files = {p.parent.name for p in SHIPPED_ENEMY_MODELS.glob("models/*/model.zip")}
        assert set(index["models"]) == set(assignment.values()) == files

    def test_models_load_without_the_training_code(
        self, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        for module in ("orchestrator", "self_play", "policy_rollout"):
            monkeypatch.setitem(sys.modules, f"bot.training.{module}", None)
        assert load_enemy_assignment(SHIPPED_ENEMY_MODELS)

    def test_model_acts_as_before_the_archery_was_removed(self) -> None:
        """AC2.6 of #27: for each of these observations it chooses the action it chose
        at the commit that the file names, the last one with the archery."""
        recorded = json.loads(RECORDED_ACTIONS.read_text(encoding="utf-8"))
        [enemy] = {
            e.model_id: e for e in load_enemy_assignment(SHIPPED_ENEMY_MODELS).values()
        }.values()
        assert enemy.model_id == recorded["model_id"]
        decisions = recorded["decisions"]
        actions = [
            enemy.model.predict(
                np.array(decision["observation"], np.float32), deterministic=True
            )[0].tolist()
            for decision in decisions
        ]
        assert actions == [decision["action"] for decision in decisions]
        # The actions differ, so a model that ignored what it sees would fail
        assert len({tuple(action) for action in actions}) > 5
