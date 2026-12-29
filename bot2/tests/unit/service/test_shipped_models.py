"""The models that the Bot Service's image contains."""

import sys
from pathlib import Path

import pytest
import yaml
from gymnasium import spaces

from bot.game.quest import Quest
from bot.service.bot_manager import BotManager
from bot.service.difficulties import (
    BUILT_IN_DIFFICULTY_MAP,
    DIFFICULTY_MAP_FILE,
    NeuralNetworkEntry,
    load_difficulty_map,
)
from bot.service.enemy_assignment import (
    ASSIGNMENT_FILE,
    ENEMY_REGISTRY_DIR,
    load_enemy_assignment,
)
from bot.training.registry import ModelRegistry
from bot.training.registry.model_metadata import EnemyPlayCounts
from tests.unit.fixed_spaces_env import GAME_OBSERVATION_SIZE, FixedSpacesEnv
from tests.unit.registry_models import add_sb3_model

SHIPPED_MODELS = Path(__file__).parents[3] / "models"
SHIPPED_ENEMY_MODELS = SHIPPED_MODELS / ENEMY_REGISTRY_DIR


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

    def test_shipped_models_load_without_the_training_code(
        self, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """The Bot Service's image has no training dependencies, such as
        tensorboard, so a model whose checkpoint pickled the lineup trainer's
        learning-rate schedule must still load there."""
        for module in ("bot.training.lineups.trainer", "bot.training.lineups.spec"):
            monkeypatch.setitem(sys.modules, module, None)
        assert _unusable_models(SHIPPED_MODELS) == set()

    def test_difficulties_and_shipped_models_match(self) -> None:
        """Every shipped model plays the difficulty it is tagged with, and a
        difficulty without one plays the rule-based bot."""
        registry = ModelRegistry(SHIPPED_MODELS)
        manager = BotManager(registry=registry, http_url="", ws_url="")
        loaded = {model.model_id: model for model in manager.list_models()}
        entries = load_difficulty_map(
            SHIPPED_MODELS / DIFFICULTY_MAP_FILE, loaded
        ).entries()

        played = {
            difficulty: entry.model_id
            for difficulty, entry in entries.items()
            if isinstance(entry, NeuralNetworkEntry)
        }
        assert played == {model.difficulty: id_ for id_, model in loaded.items()}

    def test_model_of_the_old_observation_is_unusable(self, tmp_path: Path) -> None:
        """AC2.1 of #422: a model built for an observation of 282 values is left
        out."""
        registry = ModelRegistry(tmp_path)
        usable = add_sb3_model(registry)
        old = add_sb3_model(registry, env=FixedSpacesEnv(observation_size=282))
        assert _unusable_models(tmp_path) == {old}
        manager = BotManager(registry=registry, http_url="", ws_url="")
        assert [model.model_id for model in manager.list_models()] == [usable]

    def test_unusable_model_is_found(self, tmp_path: Path) -> None:
        registry = ModelRegistry(tmp_path)
        add_sb3_model(registry)
        other_size = FixedSpacesEnv(observation_size=GAME_OBSERVATION_SIZE + 1)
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

    def test_built_in_map_is_rule_based(self) -> None:
        entries = BUILT_IN_DIFFICULTY_MAP.entries()
        assert {name: entry.bot_type for name, entry in entries.items()} == {
            "easy": "rule_based",
            "medium": "rule_based",
            "hard": "rule_based",
        }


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
            plays = [e.play for e in metadata.evaluations or []]
            damage = [
                play.avg_damage for play in plays if isinstance(play, EnemyPlayCounts)
            ]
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
        for module in ("bot.training.lineups.trainer", "bot.training.lineups.spec"):
            monkeypatch.setitem(sys.modules, module, None)
        assert load_enemy_assignment(SHIPPED_ENEMY_MODELS)
