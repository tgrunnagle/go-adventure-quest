"""The model assignment, and the models that a kind of enemy may have."""

from pathlib import Path

import pytest

from bot.service.enemy_assignment import EnemyAssignmentError, load_enemy_assignment
from bot.training.registry import ModelRegistry
from tests.unit.fixed_spaces_env import FixedSpacesEnv
from tests.unit.registry_models import add_quest_model, add_sb3_model


def _assign(directory: Path, text: str) -> None:
    (directory / "assignment.yaml").write_text(text, encoding="utf-8")


class TestValidAssignment:
    def test_kinds_share_a_model(self, tmp_path: Path) -> None:
        registry = ModelRegistry(tmp_path)
        shared = add_quest_model(registry, decision_ticks=20)
        other = add_quest_model(registry, decision_ticks=4)
        _assign(tmp_path, f"skeleton: {shared}\nbrute: {shared}\narcher: {other}\n")

        assignment = load_enemy_assignment(tmp_path)

        assert {k: m.model_id for k, m in assignment.items()} == {
            "skeleton": shared,
            "brute": shared,
            "archer": other,
        }
        assert assignment["skeleton"] is assignment["brute"]
        assert assignment["skeleton"].decision_interval_ms == 400
        assert assignment["archer"].decision_interval_ms == 80

    def test_model_of_another_kind_with_the_mechanic(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """AC4.4: what counts is the mechanic, not the kind that the model played."""
        from bot.service import enemy_assignment

        kinds = enemy_assignment.ENEMY_KINDS
        monkeypatch.setattr(
            enemy_assignment, "ENEMY_KINDS", kinds | {"ghoul": kinds["skeleton"]}
        )
        model_id = add_quest_model(ModelRegistry(tmp_path), ("skeleton",))
        _assign(tmp_path, f"ghoul: {model_id}")
        assert load_enemy_assignment(tmp_path)["ghoul"].model_id == model_id

    @pytest.mark.parametrize("text", [None, "", "# no kind has a model\n", "{}"])
    def test_no_kind_has_a_model(self, tmp_path: Path, text: str | None) -> None:
        if text is not None:
            _assign(tmp_path, text)
        assert load_enemy_assignment(tmp_path) == {}
        assert load_enemy_assignment(None) == {}
        # No registry is made where there is none
        assert not (tmp_path / "index.yaml").exists()


class TestInvalidAssignment:
    """AC4.4: each stops the service, whose start this is, with an error that names the
    kind. `TestControlEnemies.test_invalid_assignment_stops_the_start`
    in test_bot_service.py goes through the entry point."""

    @pytest.mark.parametrize(
        ("kind", "trained", "settings", "reason"),
        [
            ("archer", ("skeleton",), {}, "does not know the attack mechanic 'shot'"),
            ("brute", ("skeleton", "archer"), {}, "mechanic 'charge'"),
            ("skeleton", ("skeleton",), {"decision_ticks": 21}, "decides every 420 ms"),
        ],
    )
    def test_model_does_not_fit(
        self,
        tmp_path: Path,
        kind: str,
        trained: tuple[str, ...],
        settings: dict[str, int],
        reason: str,
    ) -> None:
        model_id = add_quest_model(ModelRegistry(tmp_path), trained, **settings)
        _assign(tmp_path, f"{kind}: {model_id}")
        with pytest.raises(EnemyAssignmentError, match=f"yaml: {kind}: .*{reason}"):
            load_enemy_assignment(tmp_path)

    def test_model_of_the_archery(self, tmp_path: Path) -> None:
        model_id = add_sb3_model(ModelRegistry(tmp_path))
        _assign(tmp_path, f"brute: {model_id}")
        with pytest.raises(EnemyAssignmentError, match="brute: .*archery, not quest"):
            load_enemy_assignment(tmp_path)

    def test_model_of_another_observation(self, tmp_path: Path) -> None:
        model_id = add_sb3_model(
            ModelRegistry(tmp_path),
            env=FixedSpacesEnv(observation_size=7),
            game="quest",
            enemy_kinds=["brute"],
        )
        _assign(tmp_path, f"brute: {model_id}")
        with pytest.raises(EnemyAssignmentError, match="brute: .*observation size 7"):
            load_enemy_assignment(tmp_path)

    @pytest.mark.parametrize("has_registry", [True, False])
    def test_missing_model(self, tmp_path: Path, has_registry: bool) -> None:
        if has_registry:
            ModelRegistry(tmp_path)
        _assign(tmp_path, "archer: ppo_gen_007")
        with pytest.raises(EnemyAssignmentError, match="archer: "):
            load_enemy_assignment(tmp_path)

    def test_missing_model_file(self, tmp_path: Path) -> None:
        model_id = add_quest_model(ModelRegistry(tmp_path))
        (tmp_path / "models" / model_id / "model.zip").write_text("version git-lfs")
        _assign(tmp_path, f"archer: {model_id}")
        with pytest.raises(EnemyAssignmentError, match="archer: "):
            load_enemy_assignment(tmp_path)

    def test_script_only_kind(self, tmp_path: Path) -> None:
        """AC1.3 of issue #49, with a model that knows the mechanic of the marauder."""
        model_id = add_quest_model(ModelRegistry(tmp_path), ("skeleton",))
        _assign(tmp_path, f"marauder: {model_id}")
        with pytest.raises(
            EnemyAssignmentError, match="marauder: only follows a script"
        ):
            load_enemy_assignment(tmp_path)

    @pytest.mark.parametrize(
        ("text", "reason"),
        [
            ("dragon: ppo_gen_000", "dragon: not a kind of enemy"),
            ("archer: 7", "archer: must be the ID"),
            ("archer:", "archer: must be the ID"),
            ("[archer]", "must map kinds"),
            ("archer: [", "cannot be read"),
        ],
    )
    def test_not_an_assignment(self, tmp_path: Path, text: str, reason: str) -> None:
        _assign(tmp_path, text)
        with pytest.raises(EnemyAssignmentError, match=reason):
            load_enemy_assignment(tmp_path)
