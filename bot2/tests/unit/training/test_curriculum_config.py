"""Unit tests for the curriculum file and the checks on it (issue #309)."""

import json
from dataclasses import replace
from pathlib import Path
from typing import Any

import pytest
from typer.testing import CliRunner

from bot.cli.main import app
from bot.training.curriculum_config import (
    CurriculumConfigError,
    CurriculumFile,
    CurriculumStep,
    check_init_model,
    check_steps,
    load_base_config,
    step_config,
)
from bot.training.orchestrator_config import OrchestratorConfig
from bot.training.registry import ModelRegistry
from tests.unit.registry_models import add_sb3_model
from tests.unit.toy_game import TOY

runner = CliRunner()

VALID_STEPS = """\
  - {opponent: stationary, timesteps: 500000, min_win_rate: 0.8}
  - {opponent: self_play, timesteps: 5000000}
"""


def base_config(**settings: Any) -> OrchestratorConfig:
    """A config of a game whose learner is a player, which a curriculum needs."""
    return OrchestratorConfig(game=TOY, **settings)


def start(tmp_path: Path, steps: str, base: OrchestratorConfig | None = None) -> str:
    """The output of `train curriculum start` on a file, which it must refuse
    before it creates anything."""
    (base or base_config()).to_yaml(tmp_path / "training.yaml")
    file = tmp_path / "curriculum.yaml"
    file.write_text(f"config: training.yaml\nsteps:\n{steps}", encoding="utf-8")
    before = sorted(tmp_path.rglob("*"))
    result = runner.invoke(app, ["train", "curriculum", "start", str(file)])
    assert result.exit_code == 1, result.output
    assert isinstance(result.exception, SystemExit)
    assert sorted(tmp_path.rglob("*")) == before
    return " ".join(result.output.split())


@pytest.fixture(autouse=True)
def _workdir(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.chdir(tmp_path)


class TestCurriculumConfig:
    """The whole file is checked before anything is trained."""

    @pytest.mark.parametrize(
        ("step", "message"),
        [
            (
                "{opponent: self_play, timestep: 500000}",
                "step 3: timestep: unknown key",
            ),
            ("{opponent: self_play}", "step 3: timesteps: Field required"),
            ("{opponent: self_play, timesteps: 0}", "step 3: timesteps: Input should"),
            ("{opponent: self_play, timesteps: 5e6}", "step 3: timesteps: Input"),
            (
                "{opponent: selfplay, timesteps: 500000}",
                "step 3: opponent: unknown opponent 'selfplay': choose one of "
                "stationary",
            ),
            (
                "{opponent: self_play, timesteps: 500000, min_win_rate: 80}",
                "step 3: min_win_rate: Input should be less than or equal to 1",
            ),
            (
                "{opponent: self_play, timesteps: 500000, min_win_rate: .nan}",
                "step 3: min_win_rate: Input should",
            ),
        ],
    )
    def test_invalid_step_is_refused(
        self, tmp_path: Path, step: str, message: str
    ) -> None:
        """AC1.4: a mistake in the last step, named with its key."""
        assert message in start(tmp_path, f"{VALID_STEPS}  - {step}\n")

    @pytest.mark.parametrize(
        ("text", "message"),
        [
            ("", "must set `config` and `steps`"),
            ("steps: [", "Cannot read"),
            ("config: a.yaml\nsteps: []", "steps: List should have at least 1 item"),
            (
                "config: a.yaml\nstep: 1\nsteps: [{opponent: stationary, timesteps: 1}]",
                "step: unknown key",
            ),
            ("steps: [{opponent: stationary, timesteps: 1}]", "config: Field required"),
        ],
    )
    def test_invalid_file_is_refused(
        self, tmp_path: Path, text: str, message: str
    ) -> None:
        file = tmp_path / "curriculum.yaml"
        file.write_text(text, encoding="utf-8")
        with pytest.raises(CurriculumConfigError) as excinfo:
            CurriculumFile.from_yaml(file)
        assert message in str(excinfo.value)

    def test_base_config_mistakes_are_refused(self, tmp_path: Path) -> None:
        """A fixed model opponent, a missing file and an unknown key."""
        fixed = base_config(opponent_model_id="ppo_gen_003")
        output = start(tmp_path, VALID_STEPS, fixed)
        assert "opponent_model_id (ppo_gen_003)" in output

        file = tmp_path / "nested" / "curriculum.yaml"
        contents = CurriculumFile.model_validate(
            {
                "config": "base.yaml",
                "steps": [{"opponent": "stationary", "timesteps": 1}],
            }
        )
        with pytest.raises(CurriculumConfigError, match="base.yaml"):
            load_base_config(contents, file)
        # The path is relative to the curriculum file, not to the current directory.
        file.parent.mkdir()
        (file.parent / "base.yaml").write_text("game: toy\nnum_env: 4\n")
        with pytest.raises(CurriculumConfigError, match="num_env"):
            load_base_config(contents, file)
        (file.parent / "base.yaml").write_text("game: toy\nnum_envs: 7\n")
        assert load_base_config(contents, file).num_envs == 7

    @pytest.mark.parametrize(
        ("steps", "dependent"),
        [
            ("  - {opponent: self_play, timesteps: 999, min_win_rate: 0.5}\n", "gate"),
            (
                "  - {opponent: self_play, timesteps: 999}\n"
                "  - {opponent: stationary, timesteps: 64}\n",
                "the next step",
            ),
        ],
    )
    def test_self_play_without_snapshot_is_refused(
        self, tmp_path: Path, steps: str, dependent: str
    ) -> None:
        """AC1.5: it would leave no model for what comes after it."""
        base = base_config(snapshot_interval=1000)
        output = start(tmp_path, steps, base)
        assert "step 1 (self_play): timesteps: 999 is too short" in output
        assert dependent in output

        # Long enough, or with nothing that needs its model, it is accepted.
        gated = CurriculumStep(opponent="self_play", timesteps=1000, min_win_rate=0.5)
        short = CurriculumStep(opponent="self_play", timesteps=999)
        check_steps([gated, short], base)

    def test_unreachable_gate_is_refused(self, tmp_path: Path) -> None:
        """AC1.6: 100 wins in 100 have a lower bound of 0.963, and 10 in 10 of 0.72."""
        step = "  - {{opponent: stationary, timesteps: 64, min_win_rate: {}}}\n"
        output = start(tmp_path, step.format(0.97))
        assert "step 1 (stationary): min_win_rate: 0.97 cannot be shown" in output
        assert "eval_episodes: 100" in output
        assert "0.963" in output

        base = base_config()
        for gate, episodes in ((0.96, 100), (0.72, 10)):
            file = tmp_path / "curriculum.yaml"
            file.write_text(f"config: training.yaml\nsteps:\n{step.format(gate)}")
            steps = CurriculumFile.from_yaml(file).steps
            check_steps(steps, replace(base, eval_episodes=episodes))
        with pytest.raises(CurriculumConfigError, match="min_win_rate"):
            check_steps(steps, replace(base, eval_episodes=9))

    def test_step_config(self) -> None:
        """A step's own opponent and steps; the rest is the base's."""
        base = OrchestratorConfig(
            game=TOY,
            num_envs=3,
            opponent="stationary",
            checkpoint_dir="shared",
            init_model_id="ppo_gen_000",
        )
        step = CurriculumFile.model_validate(
            {"config": "x", "steps": [{"opponent": "self_play", "timesteps": 123}]}
        ).steps[0]
        assert step_config(base, step, "ppo_gen_004") == replace(
            base,
            opponent="self_play",
            total_timesteps=123,
            checkpoint_dir=None,
            init_model_id="ppo_gen_004",
        )

    def test_init_model_is_looked_up(self, tmp_path: Path) -> None:
        """In the registry named for the curriculum, which a look does not create."""
        registry = tmp_path / "registry"
        base = base_config(init_model_id="ppo_gen_000")
        for path in (None, str(registry)):
            with pytest.raises(CurriculumConfigError, match="--registry"):
                check_init_model(base, path)
        assert not registry.exists()
        add_sb3_model(ModelRegistry(registry))
        check_init_model(base, str(registry))
        with pytest.raises(CurriculumConfigError, match="ppo_gen_001"):
            check_init_model(replace(base, init_model_id="ppo_gen_001"), str(registry))

    def test_init_model_of_the_removed_game_is_refused(self, tmp_path: Path) -> None:
        """AC2.4 of #27: the error names the game, and does not say that the registry
        lacks the model."""
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry)
        file = registry.registry_path / "models" / model_id / "metadata.json"
        entry = json.loads(file.read_text())
        file.write_text(json.dumps(entry | {"game": "archery"}))
        with pytest.raises(CurriculumConfigError) as error:
            check_init_model(
                base_config(init_model_id=model_id), str(registry.registry_path)
            )
        assert "init_model_id" in str(error.value)
        assert "game: archery has been removed" in str(error.value)
        assert "--registry" not in str(error.value)
