"""Tests for how an evaluation's opponents are labelled, and for a model's game."""

import json
from pathlib import Path

import pytest
from pydantic import ValidationError

from bot.training.registry import ModelRegistry
from bot.training.registry.model_metadata import (
    ModelMetadata,
    OpponentEvaluation,
    PlayCounts,
    seats_label,
)
from tests.unit.registry_models import add_quest_model, add_sb3_model


class TestSeatsLabel:
    @pytest.mark.parametrize(
        ("seats", "label"),
        [
            (["stationary"], "stationary"),
            (["stationary", "stationary"], "stationary x2"),
            (["ppo_gen_001", "ppo_gen_002"], "ppo_gen_001 + ppo_gen_002"),
        ],
    )
    def test_label(self, seats: list[str], label: str) -> None:
        assert seats_label(seats) == label


class TestOpponentLabel:
    @pytest.mark.parametrize(
        ("opponent", "num_opponents", "label"),
        [
            ("stationary", 1, "stationary"),
            ("stationary", 2, "stationary x2"),
            ("ppo_gen_001,ppo_gen_002", 2, "ppo_gen_001 + ppo_gen_002"),
            # As the CLI prints `--opponent stationary,stationary`.
            ("stationary,stationary", 2, "stationary x2"),
        ],
    )
    def test_label_matches_the_cli(
        self, opponent: str, num_opponents: int, label: str
    ) -> None:
        evaluation = OpponentEvaluation(
            opponent=opponent,
            num_opponents=num_opponents,
            episodes=1,
            wins=1,
            losses=0,
            draws=0,
            win_rate=1.0,
            win_rate_low=0.2,
            win_rate_high=1.0,
        )
        assert evaluation.opponent_label == label


class TestModelMetadata:
    """The game a model is of, and what its evaluations counted."""

    @pytest.mark.parametrize("named", [True, False])
    def test_model_of_the_removed_game_is_refused(
        self, tmp_path: Path, caplog: pytest.LogCaptureFixture, named: bool
    ) -> None:
        """AC2.4: metadata that names the archery, or no game, as from when it was the
        only one, is refused with its game, and listing goes on without it."""
        registry = ModelRegistry(tmp_path / "registry")
        old, kept = add_sb3_model(registry), add_sb3_model(registry)
        file = registry.registry_path / "models" / old / "metadata.json"
        entry = json.loads(file.read_text())
        del entry["game"]
        file.write_text(json.dumps(entry | ({"game": "archery"} if named else {})))

        for read in (registry.get_metadata, registry.get_sb3_model):
            with pytest.raises(ValueError, match="game: archery has been removed"):
                read(old)
        assert [m.model_id for m in registry.list_models()] == [kept]
        assert old in caplog.text and "game: archery" in caplog.text
        # Its number is not used again, and it can be deleted.
        assert registry.get_next_generation() == 2
        assert registry.delete_model(old)

    def test_game(self, tmp_path: Path) -> None:
        registry = ModelRegistry(tmp_path / "registry")
        quest = add_quest_model(registry, ("brute",))
        _, loaded = registry.get_sb3_model(quest, device="cpu")
        assert (loaded.game, loaded.enemy_kinds) == ("quest", ["brute"])
        with pytest.raises(ValidationError, match="Unknown game 'chess'"):
            ModelMetadata.model_validate(loaded.model_dump() | {"game": "chess"})

    def test_evaluation_reads_back_with_its_counts(self) -> None:
        counts = PlayCounts(
            avg_reward=0.5, avg_kills=0.25, avg_deaths=1.0, avg_damage=42.0
        )
        evaluation = OpponentEvaluation(
            opponent="scripted_hero",
            num_opponents=2,
            episodes=4,
            wins=1,
            losses=3,
            draws=0,
            win_rate=0.25,
            win_rate_low=0.0,
            win_rate_high=0.5,
            play=counts,
        )
        read = OpponentEvaluation.model_validate_json(evaluation.model_dump_json())
        assert read.play == counts
        assert "42.0 damage" in counts.describe()
