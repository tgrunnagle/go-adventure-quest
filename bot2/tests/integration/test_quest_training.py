"""Integration tests for training, resuming and evaluating a model of the quest.

The server must run with TRAINING_STEP_API_ENABLED=true (`task compose` sets it).
Criteria are those of issue #22.
"""

import os
import subprocess
import sys
import time
from dataclasses import asdict
from pathlib import Path

import pytest

from bot.cli.run_tracker import RunTracker, TrainingRun
from bot.config import PPOConfig, PPOCoreConfig
from bot.training.orchestrator_config import OrchestratorConfig, TrainingGameConfig
from bot.training.registry import EnemyPlayCounts, ModelRegistry, PlayCounts
from tests.conftest import requires_server

TOTAL = 3072
NUM_ENVS = 4
ROLLOUT = 512
KINDS = ["skeleton", "brute"]
COMMAND_TIMEOUT_SECONDS = 300


def _config(path: Path, **settings: object) -> Path:
    """A short run: of the quest, unless the settings say otherwise."""
    values: dict[str, object] = {
        "game": "quest",
        "enemy_kinds": KINDS,
        "opponent": "scripted_hero",
        "decision_steps": 2,
        "num_envs": NUM_ENVS,
        "total_timesteps": TOTAL,
        "ppo_config": PPOConfig(
            core=PPOCoreConfig(n_steps=ROLLOUT // NUM_ENVS, batch_size=128, n_epochs=2)
        ).model_dump(),
        "log_interval": ROLLOUT,
        "checkpoint_interval": 1024,
        "eval_interval": 10**9,
        "eval_episodes": 8,
        "seed": 1,
    }
    OrchestratorConfig.from_dict(values | settings).to_yaml(path)
    return path


def _bot(workdir: Path, *arguments: str, exit_code: int = 0) -> str:
    """Run a command of the CLI as a user does, and return what it printed on one
    line."""
    result = subprocess.run(  # noqa: S603  argv is sys.executable plus our CLI args, no shell
        [sys.executable, "-m", "bot.cli", *arguments],
        cwd=workdir,
        # What the display draws does not fit the code page of a pipe on Windows
        env=os.environ | {"PYTHONUTF8": "1"},
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        timeout=COMMAND_TIMEOUT_SECONDS,
    )
    output = " ".join(result.stdout.decode(errors="replace").split())
    assert result.returncode == exit_code, output
    return output


def _wait_until_stopped(tracker: RunTracker, run_id: str) -> TrainingRun:
    """The run, once its trainer has ended."""
    deadline = time.monotonic() + COMMAND_TIMEOUT_SECONDS
    while True:
        run = tracker.get_run(run_id)
        assert run is not None
        if run.pid is None and run.state != "pending":
            return run
        assert time.monotonic() < deadline
        time.sleep(0.1)


@pytest.mark.integration
class TestQuestTraining:
    @requires_server
    def test_run_registers_an_evaluated_model(
        self, tmp_path: Path, server_url: str
    ) -> None:
        """AC3.1"""
        config = _config(tmp_path / "quest.yaml")
        output = _bot(
            tmp_path, "train", "start", "--config", str(config), "--server", server_url
        )
        assert "Win rate vs scripted_hero x2" in output

        [metadata] = ModelRegistry(tmp_path / "model_registry").list_models()
        assert (metadata.game, metadata.enemy_kinds) == ("quest", KINDS)
        assert metadata.decision_ticks == 8
        assert metadata.training_metrics.total_timesteps == TOTAL
        [evaluation] = metadata.evaluations
        assert (evaluation.opponent, evaluation.num_opponents) == ("scripted_hero", 2)
        assert evaluation.episodes == 8
        assert evaluation.wins + evaluation.losses + evaluation.draws == 8
        assert isinstance(evaluation.play, EnemyPlayCounts)
        # Eight untrained enemies do hit somebody
        assert evaluation.play.avg_damage > 0
        assert evaluation.play.avg_deaths == evaluation.losses / 8

    @requires_server
    def test_stopped_run_resumes(self, tmp_path: Path, server_url: str) -> None:
        """AC3.2: from its checkpoint, to the total steps and the registry."""
        config = _config(tmp_path / "quest.yaml", total_timesteps=10**7)
        tracker = RunTracker(tmp_path / ".training_runs")
        start = ["train", "start", "-b", "--config", str(config)]
        _bot(tmp_path, *start, "--server", server_url)
        [run] = tracker.list_runs()
        try:
            _bot(tmp_path, "train", "stop", "--run-id", run.run_id)
            log = tracker.log_path(run.run_id)
            stopped = _wait_until_stopped(tracker, run.run_id)
        finally:
            _bot(tmp_path, "train", "stop", "--force", "--run-id", run.run_id)
        assert stopped.state == "stopped", log.read_text(encoding="utf-8")
        assert stopped.last_checkpoint is not None
        assert ModelRegistry(tmp_path / "model_registry").list_models() == []

        total = stopped.timesteps + 2 * ROLLOUT
        output = _bot(
            tmp_path,
            *("train", "resume", "--run-id", run.run_id, "--timesteps", str(total)),
        )
        assert "Training completed" in output
        assert f"at timestep {stopped.timesteps}" in log.read_text(encoding="utf-8")
        [metadata] = ModelRegistry(tmp_path / "model_registry").list_models()
        assert (metadata.game, metadata.enemy_kinds) == ("quest", KINDS)
        assert metadata.training_metrics.total_timesteps >= total

    @requires_server
    def test_registry_with_both_games(self, tmp_path: Path, server_url: str) -> None:
        """AC3.3: each model is evaluated with its own game, and one of the other game
        is refused as an opponent and as a starting model."""
        quest = _config(tmp_path / "quest.yaml", total_timesteps=ROLLOUT)
        archery = _config(
            tmp_path / "archery.yaml",
            game="archery",
            enemy_kinds=None,
            opponent="stationary",
            decision_steps=1,
            total_timesteps=ROLLOUT,
            game_config=asdict(
                TrainingGameConfig(room_name="Both", max_game_duration_sec=4)
            ),
        )
        server = ("--server", server_url)
        for config in (quest, archery):
            _bot(tmp_path, "train", "start", "--config", str(config), *server)
        registry = ModelRegistry(tmp_path / "model_registry")
        of_quest, of_archery = registry.list_models()
        assert (of_quest.game, of_archery.game) == ("quest", "archery")
        assert isinstance(of_archery.evaluations[0].play, PlayCounts)
        for metadata in (of_quest, of_archery):
            model, _ = registry.get_sb3_model(metadata.model_id, device="cpu")
            assert model.num_timesteps == ROLLOUT

        evaluate = ("model", "evaluate", "--episodes", "2", *server)
        opponent = ("--opponent", "scripted_hero")
        output = _bot(tmp_path, *evaluate, of_quest.model_id, *opponent)
        assert "Game: quest" in output and "Avg Damage" in output
        output = _bot(tmp_path, *evaluate, "--max-steps", "50", of_archery.model_id)
        assert "Game: archery" in output and "Avg Shots" in output

        for model, other in ((of_quest, of_archery), (of_archery, of_quest)):
            refused = (*evaluate, model.model_id, "--opponent", other.model_id)
            output = _bot(tmp_path, *refused, exit_code=1)
            assert "game: quest" in output and "game: archery" in output
        for config, other in ((quest, of_archery), (archery, of_quest)):
            start = ("train", "start", "--config", str(config), *server)
            refused = (*start, "--init-model-id", other.model_id)
            output = _bot(tmp_path, *refused, exit_code=1)
            assert "game: quest" in output and "game: archery" in output
        assert len(registry.list_models()) == 2
