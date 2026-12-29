"""Tests for `bot model` commands on a registry holding both model formats."""

import json
import re
import shutil
import tempfile
from collections.abc import Iterator
from functools import partial
from pathlib import Path
from typing import Any

import pytest
import torch
from stable_baselines3 import PPO
from stable_baselines3.common.vec_env import DummyVecEnv
from typer.testing import CliRunner, Result

from bot.cli.commands import model as model_cli
from bot.cli.main import app
from bot.cli.utils.output import console
from bot.config import NetworkConfig
from bot.gym import SteppedVecEnv
from bot.gym.model_opponent import ModelOpponent
from bot.gym.opponents import StationaryOpponent
from bot.training.orchestrator_config import OrchestratorConfig
from bot.training.registry import (
    ModelRegistry,
    OpponentEvaluation,
    PlayCounts,
    StorageBackend,
    TrainingMetrics,
    model_registry,
)
from tests.unit.fake_game_env import FakeGameEnv
from tests.unit.fake_quest_server import ARCHER, BRUTE, FakeQuestServer
from tests.unit.fake_training_server import FakeTrainingServer
from tests.unit.fixed_spaces_env import OLD_SPACES, FixedSpacesEnv
from tests.unit.native_registry_entry import add_native_entry
from tests.unit.registry_models import add_quest_model, add_sb3_model, quest_spaces_env
from tests.unit.toy_game import TOY, ToyGame

runner = CliRunner()

toy_env = partial(FakeGameEnv, game=ToyGame())


@pytest.fixture
def wide_console(monkeypatch: pytest.MonkeyPatch) -> None:
    """Render the CLI's tables 200 columns wide, whatever COLUMNS was when the
    console was made, so that no cell is cut short."""
    monkeypatch.setattr(console, "_width", 200)
    monkeypatch.setattr(console, "_height", 50)


@pytest.fixture
def mixed_registry() -> Iterator[Path]:
    """A native model at generation 0 (best K/D) and an SB3 one at 1 (latest)."""
    metrics = TrainingMetrics(
        total_episodes=10,
        total_timesteps=2048,
        average_reward=1.0,
        average_episode_length=32.0,
        win_rate=0.5,
        average_kills=1.0,
        average_deaths=1.0,
        kills_deaths_ratio=1.0,
    )
    with tempfile.TemporaryDirectory() as tmpdir:
        path = Path(tmpdir) / "registry"
        registry = ModelRegistry(path)
        add_native_entry(
            registry,
            0,
            metrics.model_copy(update={"kills_deaths_ratio": 2.0}),
            game=TOY,
        )
        registry.register_sb3_model(
            model=PPO("MlpPolicy", FixedSpacesEnv(), device="cpu"),
            generation=1,
            opponent_model_id="ppo_gen_000",
            training_metrics=metrics,
            hyperparameters={},
            training_duration_seconds=1.0,
            game=TOY,
        )
        yield path


def _cells(line: str) -> list[str]:
    """A table line's cells. The header's rules are heavy where the terminal can
    show them and light where rich substitutes safe box characters, as on
    Windows."""
    return [c.strip() for c in re.split("[│┃]", line)]


def _row(stdout: str, model_id: str) -> str:
    lines = [line for line in stdout.splitlines() if model_id in line]
    assert len(lines) == 1, stdout
    return lines[0]


class TestModelCli:
    """`bot model` on a registry with native and SB3 entries."""

    def test_list_shows_format(self, mixed_registry: Path) -> None:
        """`model list` prints both entries, each with its format."""
        result = runner.invoke(
            app, ["model", "list", "--registry", str(mixed_registry)]
        )

        assert result.exit_code == 0, result.stdout
        assert "Format" in result.stdout
        assert "native" in _row(result.stdout, "ppo_gen_000")
        assert "sb3" in _row(result.stdout, "ppo_gen_001")

    def test_list_best_selects_by_kd_ratio(self, mixed_registry: Path) -> None:
        """`--best` shows the entry with the highest K/D ratio (here native)."""
        result = runner.invoke(
            app, ["model", "list", "--best", "--registry", str(mixed_registry)]
        )

        assert result.exit_code == 0, result.stdout
        assert "Model ID: ppo_gen_000" in result.stdout
        assert "ppo_gen_001" not in result.stdout
        assert "Format: native" in result.stdout

    def test_list_latest_shows_sb3_entry(self, mixed_registry: Path) -> None:
        """`--latest` shows the newest entry, an SB3 one, without loading it."""
        result = runner.invoke(
            app, ["model", "list", "--latest", "--registry", str(mixed_registry)]
        )

        assert result.exit_code == 0, result.stdout
        assert "Model ID: ppo_gen_001" in result.stdout
        assert "Format: sb3" in result.stdout
        assert "Action Dims: [3, 2]" in result.stdout

    @pytest.mark.parametrize("flag", ["--best", "--latest"])
    def test_list_single_entry_empty_registry(self, flag: str) -> None:
        """`--best` and `--latest` report an empty registry instead of failing."""
        with tempfile.TemporaryDirectory() as tmpdir:
            result = runner.invoke(app, ["model", "list", flag, "--registry", tmpdir])

        assert result.exit_code == 0, result.stdout
        assert "No models in registry" in result.stdout

    def test_show_native_entry(self, mixed_registry: Path) -> None:
        """`model show` on a native entry prints its format and hidden sizes."""
        result = runner.invoke(
            app, ["model", "show", "ppo_gen_000", "--registry", str(mixed_registry)]
        )

        assert result.exit_code == 0, result.stdout
        assert "Format: native" in result.stdout
        assert "Hidden Size: 16" in result.stdout

    def test_show_prints_the_network(self, tmp_path: Path) -> None:
        """A model that records its network shows it, and one that does not says so."""
        registry = ModelRegistry(tmp_path)
        network = NetworkConfig(hidden_sizes=[32, 16], activation="relu")
        recorded = add_sb3_model(
            registry,
            network=network,
            hyperparameters={"network": network.model_dump()},
        )
        unrecorded = add_sb3_model(registry)

        def show(model_id: str) -> str:
            result = runner.invoke(
                app, ["model", "show", model_id, "--registry", str(tmp_path)]
            )
            assert result.exit_code == 0, result.stdout
            return result.stdout

        assert "Network: mlp" in show(recorded)
        assert "Hidden Sizes: 32, 16" in show(recorded)
        assert "Network: unknown" in show(unrecorded)
        assert "Hidden Sizes: unknown" in show(unrecorded)

    def test_list_fits_80_columns(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """In 80 columns the row still shows its generation, K/D ratio and date in full,
        and something of every other cell."""
        monkeypatch.setattr(console, "_width", 80)
        monkeypatch.setattr(console, "_height", 50)
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry)
        path = str(registry.registry_path)
        result = runner.invoke(app, ["model", "list", "--registry", path])
        assert result.exit_code == 0, result.stdout
        row = _row(result.stdout, model_id)
        # The table's right border is there, so nothing was cut off.
        assert len(row) <= 80 and row.rstrip()[-1] in "│┃", result.stdout
        cells = _cells(row)[1:-1]
        assert all(cells), result.stdout
        created = f"{registry.get_metadata(model_id).created_at:%Y-%m-%d}"
        for cell in ("0", TOY, "sb3", "0.00", created):
            assert cell in cells, result.stdout


def _without_new_fields(entry: dict[str, Any]) -> dict[str, Any]:
    """A registry entry without the fields that a model need not have."""
    old = {
        name: value
        for name, value in entry.items()
        if name not in ("git_commit", "decision_ticks")
    }
    old["evaluations"] = [
        {name: value for name, value in evaluation.items() if name != "play"}
        for evaluation in entry["evaluations"]
    ]
    return old


@pytest.mark.usefixtures("wide_console")
class TestManagedModels:
    """`bot model` list, compare, export and delete on models of the quest."""

    @pytest.fixture
    def registry(self, tmp_path: Path) -> ModelRegistry:
        """ppo_gen_000, and ppo_gen_001, which kills more and dies less."""
        registry = ModelRegistry(tmp_path / "registry")
        for generation, (kills, deaths) in enumerate([(1.0, 2.0), (4.0, 1.0)]):
            registry.register_sb3_model(
                model=PPO("MlpPolicy", quest_spaces_env(), device="cpu"),
                generation=generation,
                opponent_model_id=None,
                training_metrics=TrainingMetrics(
                    total_episodes=10,
                    total_timesteps=2048,
                    average_reward=0.5,
                    average_episode_length=32.0,
                    win_rate=0.5,
                    average_kills=kills,
                    average_deaths=deaths,
                    kills_deaths_ratio=kills / deaths,
                ),
                hyperparameters={},
                training_duration_seconds=1.0,
                game="quest",
                notes="kept for the test",
            )
        return registry

    @staticmethod
    def _model(registry: ModelRegistry, *arguments: str, answer: str = "") -> Result:
        return runner.invoke(
            app,
            ["model", *arguments, "--registry", str(registry.registry_path)],
            input=answer,
        )

    def test_list_filters_by_generation(self, registry: ModelRegistry) -> None:
        listed = self._model(registry, "list", "--generation", "1").stdout
        assert "ppo_gen_001" in listed and "ppo_gen_000" not in listed
        none = self._model(registry, "list", "--generation", "7").stdout
        assert "No models found for generation 7" in none

    def test_show_prints_the_notes(self, registry: ModelRegistry) -> None:
        shown = self._model(registry, "show", "ppo_gen_000").stdout
        assert "Notes: kept for the test" in shown

    @pytest.mark.parametrize("order", [(0, 1), (1, 0)])
    def test_compare_names_the_better_one(
        self, registry: ModelRegistry, order: tuple[int, int]
    ) -> None:
        """Fewer deaths are better, and equal values have no winner."""
        result = self._model(
            registry, "compare", *(f"ppo_gen_{generation:03d}" for generation in order)
        )
        assert result.exit_code == 0, result.stdout
        winners = {
            cells[1]: cells[4]
            for line in result.stdout.splitlines()
            if len(cells := _cells(line)) == 6
        }
        assert {
            metric: winners[metric]
            for metric in ("K/D Ratio", "Avg Kills", "Avg Deaths", "Win Rate")
        } == {
            "K/D Ratio": "ppo_gen_001",
            "Avg Kills": "ppo_gen_001",
            "Avg Deaths": "ppo_gen_001",
            "Win Rate": "-",
        }
        assert "ppo_gen_001 is better overall" in result.stdout

    def test_export_writes_the_model(
        self, registry: ModelRegistry, tmp_path: Path
    ) -> None:
        """The file is the registry's archive, in a directory made for it."""
        output = tmp_path / "new" / "model.zip"
        result = self._model(registry, "export", "ppo_gen_001", "-o", str(output))
        assert result.exit_code == 0, result.stdout
        source = registry.registry_path / "models" / "ppo_gen_001" / "model.zip"
        assert output.read_bytes() == source.read_bytes()

    def test_export_without_the_file_fails(
        self, registry: ModelRegistry, tmp_path: Path
    ) -> None:
        (registry.registry_path / "models" / "ppo_gen_001" / "model.zip").unlink()
        output = tmp_path / "model.zip"
        result = self._model(registry, "export", "ppo_gen_001", "-o", str(output))
        assert result.exit_code == 1
        assert "Checkpoint file not found" in " ".join(result.output.split())
        assert not output.exists()

    def test_delete_asks_first(self, registry: ModelRegistry) -> None:
        kept = self._model(registry, "delete", "ppo_gen_000", answer="n\n")
        assert "Cancelled" in kept.stdout
        assert [m.model_id for m in registry.list_models()] == [
            "ppo_gen_000",
            "ppo_gen_001",
        ]
        deleted = self._model(registry, "delete", "ppo_gen_000", answer="y\n")
        assert deleted.exit_code == 0, deleted.stdout
        assert [m.model_id for m in registry.list_models()] == ["ppo_gen_001"]

    @pytest.mark.parametrize(
        "arguments",
        [
            ("compare", "ppo_gen_000", "ppo_gen_009"),
            ("export", "ppo_gen_009", "-o", "model.zip"),
            ("delete", "ppo_gen_009", "--force"),
            ("show", "ppo_gen_009"),
        ],
    )
    def test_unknown_model_fails(
        self, registry: ModelRegistry, arguments: tuple[str, ...]
    ) -> None:
        result = self._model(registry, *arguments)
        assert result.exit_code == 1
        assert "ppo_gen_009" in result.output


class TestOldEntry:
    """An SB3 entry without play counts, a commit or a decision interval."""

    @pytest.fixture
    def old_registry(self, tmp_path: Path) -> Path:
        path = tmp_path / "registry"
        registry = ModelRegistry(path)
        metrics = TrainingMetrics(
            total_episodes=10,
            total_timesteps=2048,
            average_reward=1.0,
            average_episode_length=32.0,
            win_rate=0.75,
            average_kills=0.75,
            average_deaths=0.25,
            kills_deaths_ratio=3.0,
        )
        model_id = registry.register_sb3_model(
            model=PPO("MlpPolicy", FixedSpacesEnv(), device="cpu"),
            generation=0,
            opponent_model_id=None,
            training_metrics=metrics,
            hyperparameters={},
            training_duration_seconds=1.0,
            game=TOY,
            evaluations=[
                OpponentEvaluation(
                    opponent="stationary",
                    episodes=4,
                    wins=3,
                    losses=1,
                    draws=0,
                    win_rate=0.75,
                    win_rate_low=0.3,
                    win_rate_high=0.95,
                )
            ],
            # Not the default, so that the default is seen to come from its absence
            decision_ticks=12,
        )
        file = path / "models" / model_id / "metadata.json"
        text = json.dumps(_without_new_fields(json.loads(file.read_text())))
        assert "git_commit" not in text
        assert "play" not in text
        assert "decision_ticks" not in text
        file.write_text(text)
        return path

    def test_loads_and_shows(self, old_registry: Path) -> None:
        """AC2.4 of #280: the entry loads, with neither counts nor a commit."""
        registry = ModelRegistry(old_registry)
        [listed] = registry.list_models()
        _, loaded = registry.get_sb3_model("ppo_gen_000", device="cpu")
        for metadata in (listed, loaded):
            assert metadata.git_commit is None
            assert [e.play for e in metadata.evaluations] == [None]

        result = runner.invoke(
            app, ["model", "show", "ppo_gen_000", "--registry", str(old_registry)]
        )
        assert result.exit_code == 0, result.stdout
        assert "3/1/0 W/L/D" in result.stdout
        assert "Code Commit: unknown" in result.stdout

    def test_loads_without_decision_ticks(self, old_registry: Path) -> None:
        """AC1.1 of #412: the entry loads with 4 ticks, 80 ms, from list_models()
        and from get_sb3_model(), and `model show` prints that."""
        registry = ModelRegistry(old_registry)
        [listed] = registry.list_models()
        _, loaded = registry.get_sb3_model("ppo_gen_000", device="cpu")
        for metadata in (listed, loaded):
            assert metadata.decision_ticks == 4
            assert metadata.decision_interval_ms == 80

        result = runner.invoke(
            app, ["model", "show", "ppo_gen_000", "--registry", str(old_registry)]
        )
        assert result.exit_code == 0, result.stdout
        assert "Decision Interval: 80 ms" in result.stdout

    def test_shows_in_the_dashboard(self, old_registry: Path, tmp_path: Path) -> None:
        """AC2.4 of #280: `bot dashboard` reads the entry."""
        result = runner.invoke(app, ["dashboard", "summary", "-r", str(old_registry)])
        assert result.exit_code == 0, result.stdout
        assert "3.00" in result.stdout  # K/D

        output = tmp_path / "reports"
        result = runner.invoke(
            app, ["dashboard", "generate", "-r", str(old_registry), "-o", str(output)]
        )
        assert result.exit_code == 0, result.stdout
        pages = [page.read_text(encoding="utf-8") for page in output.glob("*.html")]
        assert any("ppo_gen_000" in page for page in pages)


class TestNewEntry:
    """An entry that holds a commit and the play counts."""

    def test_show_prints_commit_and_play_counts(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        monkeypatch.setattr(model_registry, "checkout_commit", lambda: "c0ffee" * 6)
        registry = ModelRegistry(tmp_path / "registry")
        play = PlayCounts(
            avg_reward=1.5, avg_kills=0.75, avg_deaths=0.25, avg_damage=12.5
        )
        evaluation = OpponentEvaluation(
            opponent="stationary",
            episodes=4,
            wins=3,
            losses=1,
            draws=0,
            win_rate=0.75,
            win_rate_low=0.3,
            win_rate_high=0.95,
            play=play,
        )
        model_id = add_sb3_model(registry, evaluations=[evaluation])

        result = runner.invoke(
            app, ["model", "show", model_id, "--registry", str(registry.registry_path)]
        )

        assert result.exit_code == 0, result.stdout
        # The panel wraps long lines and frames each one.
        text = " ".join(result.stdout.replace("│", " ").split())
        assert f"Code Commit: {'c0ffee' * 6}" in text
        assert play.describe() in text
        assert "vs stationary: win rate" in text

    def test_show_names_how_many_opponents_a_free_for_all_had(
        self, tmp_path: Path
    ) -> None:
        registry = ModelRegistry(tmp_path / "registry")
        evaluation = OpponentEvaluation(
            opponent="stationary",
            num_opponents=2,
            episodes=1,
            wins=1,
            losses=0,
            draws=0,
            win_rate=1.0,
            win_rate_low=0.2,
            win_rate_high=1.0,
        )
        model_id = add_sb3_model(registry, evaluations=[evaluation])

        result = runner.invoke(
            app, ["model", "show", model_id, "--registry", str(registry.registry_path)]
        )

        assert result.exit_code == 0, result.stdout
        assert "vs stationary x2: win rate" in result.stdout

    def test_show_names_each_opponent_of_a_mixed_free_for_all(
        self, tmp_path: Path
    ) -> None:
        registry = ModelRegistry(tmp_path / "registry")
        evaluation = OpponentEvaluation(
            opponent="stationary,ppo_gen_000",
            num_opponents=2,
            episodes=1,
            wins=1,
            losses=0,
            draws=0,
            win_rate=1.0,
            win_rate_low=0.2,
            win_rate_high=1.0,
        )
        model_id = add_sb3_model(registry, evaluations=[evaluation])

        result = runner.invoke(
            app, ["model", "show", model_id, "--registry", str(registry.registry_path)]
        )

        assert result.exit_code == 0, result.stdout
        assert "vs stationary + ppo_gen_000: win rate" in result.stdout


class TestModelEvaluate:
    """`bot model evaluate` plays episodes on the stepped environment."""

    def test_evaluate_prints_kills_deaths_and_episodes(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        metrics = TrainingMetrics(
            total_episodes=1,
            total_timesteps=64,
            average_reward=0.0,
            average_episode_length=1.0,
            win_rate=0.0,
            average_kills=0.0,
            average_deaths=0.0,
            kills_deaths_ratio=0.0,
        )
        registry = ModelRegistry(tmp_path / "registry")
        registry.register_sb3_model(
            model=PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu"),
            generation=0,
            opponent_model_id=None,
            training_metrics=metrics,
            hyperparameters={},
            training_duration_seconds=1.0,
            game=TOY,
        )
        server = FakeTrainingServer()
        real_env = model_cli.SteppedVecEnv

        def env_on_fake_server(*args: object, **kwargs: object) -> object:
            return real_env(*args, transport=server.transport, **kwargs)  # ty: ignore[invalid-argument-type]

        monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)

        result = runner.invoke(
            app,
            [
                "model",
                "evaluate",
                "ppo_gen_000",
                "--registry",
                str(tmp_path / "registry"),
                "--episodes",
                "3",
                "--max-steps",
                "5",
                "--seed",
                "1",
            ],
        )

        assert result.exit_code == 0, result.stdout
        assert "Opponent: stationary" in result.stdout
        table = result.stdout.split("Evaluation Results")[1]
        assert _row(table, "Episodes").split()[-2] == "3"
        assert _row(table, "│ Kills").split()[-2] == "0"
        assert _row(table, "│ Deaths").split()[-2] == "0"
        assert _row(table, "│ Draws").split()[-2] == "3"
        assert _row(table, "│ Wins  ").split()[-2] == "0"
        assert _row(table, "│ Win Rate 95% CI").split()[-4:-1] == [
            "0.000",
            "to",
            "0.561",
        ]
        # Three 5-step episodes, one per room: one reset, five steps, one reset, one close.
        assert len(server.step_requests()) == 1 + 5 + 1 + 1

    def test_evaluate_checkpoint_file(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """A checkpoint path is evaluated directly, with its step count shown."""
        model = PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu")
        model.num_timesteps = 2_000_000
        checkpoint = tmp_path / "checkpoint_2000000.zip"
        model.save(checkpoint)
        server = FakeTrainingServer()
        real_env = model_cli.SteppedVecEnv

        def env_on_fake_server(*args: object, **kwargs: object) -> object:
            return real_env(*args, transport=server.transport, **kwargs)  # ty: ignore[invalid-argument-type]

        monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)

        result = runner.invoke(
            app,
            [
                "model",
                "evaluate",
                str(checkpoint),
                "--registry",
                str(tmp_path / "registry"),
                "--episodes",
                "2",
                "--max-steps",
                "3",
            ],
        )

        assert result.exit_code == 0, result.stdout
        assert "Steps trained: 2,000,000" in result.stdout
        table = result.stdout.split("Evaluation Results")[1]
        assert _row(table, "Episodes").split()[-2] == "2"

    def test_evaluate_seeds_the_rooms(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        checkpoint = tmp_path / "checkpoint_0.zip"
        PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu").save(checkpoint)
        envs = TestEvaluateCommand._record_envs(monkeypatch)
        result = TestEvaluateCommand._evaluate(
            str(checkpoint), tmp_path, "--opponent", "stationary", "--seed", "3"
        )
        assert result.exit_code == 0, result.stdout
        assert "Opponent: stationary\n" in result.stdout
        [env] = envs
        assert isinstance(env.opponent, StationaryOpponent)
        assert env.run_seed == 3

    def test_evaluate_free_for_all(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """Each opponent has a player, and one kill does not win."""
        checkpoint = tmp_path / "checkpoint_0.zip"
        PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu").save(checkpoint)
        server = FakeTrainingServer()
        real_env = model_cli.SteppedVecEnv
        envs: list[SteppedVecEnv] = []

        class KillingEnv(real_env):
            """The agent kills one opponent in each step."""

            def step_wait(self) -> Any:
                agent = self.agent_id(0)
                room = server.rooms[0]
                victim = next(p for p in room.kills if p not in {agent, *room.dead})
                server.kill(0, agent, victim)
                return super().step_wait()

        def env_on_fake_server(*args: Any, **kwargs: Any) -> object:
            envs.append(KillingEnv(*args, transport=server.transport, **kwargs))
            return envs[-1]

        monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)
        result = runner.invoke(
            app,
            [
                *("model", "evaluate", str(checkpoint), "--opponent", "stationary"),
                *("--num-opponents", "2", "--episodes", "1"),
            ],
        )

        assert result.exit_code == 0, result.stdout
        assert "Opponent: stationary x2\n" in result.stdout
        [env] = envs
        assert len(env.opponents) == 2
        table = result.stdout.split("Evaluation Results")[1]
        assert _row(table, "│ Wins  ").split()[-2] == "1"
        assert _row(table, "│ Kills").split()[-2] == "2"
        assert _row(table, "Avg Episode Length").split()[-2] == "2.0"

    def test_evaluate_free_for_all_with_mixed_opponents(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """A comma-separated --opponent names one opponent per seat."""
        registry = ModelRegistry(tmp_path)
        model_id = add_sb3_model(registry)
        envs = TestEvaluateCommand._record_envs(monkeypatch)
        result = TestEvaluateCommand._evaluate(
            model_id, tmp_path, "--opponent", f"stationary, {model_id}"
        )
        assert result.exit_code == 0, result.stdout
        assert f"Opponent: stationary + {model_id}\n" in result.stdout
        [env] = envs
        kinds = [type(opponent) for opponent in env.opponents]
        assert kinds == [StationaryOpponent, ModelOpponent]

    @pytest.mark.parametrize(
        ("opponent", "extra", "message"),
        [
            ("stationary,stationary", ["--num-opponents", "3"], "but --num-opponents"),
            ("stationary,,stationary", [], "empty name"),
            ("a,b,c,d", [], "at most 3 fit"),
        ],
    )
    def test_evaluate_rejects_a_bad_opponent_list(
        self, opponent: str, extra: list[str], message: str
    ) -> None:
        result = runner.invoke(
            app, ["model", "evaluate", "ppo_gen_000", "--opponent", opponent, *extra]
        )
        assert result.exit_code == 1
        assert message in " ".join(result.stdout.split())

    def test_evaluate_rejects_more_opponents_than_the_observation_holds(self) -> None:
        result = runner.invoke(
            app, ["model", "evaluate", "ppo_gen_000", "--num-opponents", "4"]
        )
        assert result.exit_code == 2

    @pytest.mark.parametrize("source", ["registry", "checkpoint"])
    def test_evaluate_seed_fixes_the_sampled_actions(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch, source: str
    ) -> None:
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry, seed=7)
        path = registry.registry_path / registry.get_metadata(model_id).checkpoint_path
        real_env = model_cli.SteppedVecEnv

        def agent_actions(seed: int) -> list[Any]:
            server = FakeTrainingServer()

            def env_on_fake_server(*args: Any, **kwargs: Any) -> object:
                return real_env(*args, transport=server.transport, **kwargs)

            monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)
            result = runner.invoke(
                app,
                [
                    "model",
                    "evaluate",
                    model_id if source == "registry" else str(path),
                    "--registry",
                    str(registry.registry_path),
                    "--episodes",
                    "2",
                    "--max-steps",
                    "10",
                    "--seed",
                    str(seed),
                ],
            )
            assert result.exit_code == 0, result.stdout
            return [
                room.get("actions")
                for body in server.step_requests()
                for room in body["rooms"]
            ]

        assert agent_actions(3) == agent_actions(3) != agent_actions(4)

    @pytest.mark.parametrize("name", ["checkpoints/nope.zip", "nope.zip", "runs/nope"])
    def test_evaluate_missing_checkpoint_fails(self, tmp_path: Path, name: str) -> None:
        """A mistyped path is not reported as a missing model."""
        result = runner.invoke(
            app, ["model", "evaluate", name, "--registry", str(tmp_path / "registry")]
        )
        assert result.exit_code == 1
        assert f"Checkpoint not found: {name}" in " ".join(result.stdout.split())

    def test_evaluate_non_sb3_file_fails(self, tmp_path: Path) -> None:
        legacy = tmp_path / "checkpoint_50000.pt"
        legacy.write_bytes(b"not an archive")
        result = runner.invoke(app, ["model", "evaluate", str(legacy)])
        assert result.exit_code == 1
        assert "predates the SB3 format" in " ".join(result.stdout.split())

    @pytest.mark.parametrize(("observation_size", "action_dims"), OLD_SPACES)
    def test_evaluate_space_mismatch_fails(
        self,
        tmp_path: Path,
        monkeypatch: pytest.MonkeyPatch,
        observation_size: int,
        action_dims: list[int],
    ) -> None:
        """AC5.1: an old checkpoint is refused before an environment is built."""
        checkpoint = tmp_path / "checkpoint_100.zip"
        env = FixedSpacesEnv(observation_size, action_dims)
        PPO("MlpPolicy", env, device="cpu").save(checkpoint)
        built: list[object] = []
        monkeypatch.setattr(model_cli, "SteppedVecEnv", built.append)

        result = runner.invoke(app, ["model", "evaluate", str(checkpoint)])

        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert f"observation size {observation_size} (expected" in output
        assert f"action dims {action_dims} (expected" in output
        assert built == []

    def test_evaluate_unknown_opponent_fails(self, mixed_registry: Path) -> None:
        result = runner.invoke(
            app,
            [
                "model",
                "evaluate",
                "ppo_gen_001",
                "--registry",
                str(mixed_registry),
                "--opponent",
                "ppo_gen_042",
            ],
        )
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert "choose one of stationary, or the" in output
        assert "ID of a model in the registry" in output

    def test_evaluate_against_unloadable_model_fails(
        self, mixed_registry: Path
    ) -> None:
        result = runner.invoke(
            app,
            [
                "model",
                "evaluate",
                "ppo_gen_001",
                "--registry",
                str(mixed_registry),
                "--opponent",
                "ppo_gen_000",
            ],
        )
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert "Failed to load opponent 'ppo_gen_000'" in output
        assert "predates the SB3 format" in output

    def test_evaluate_against_a_registry_model(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """The model named by --opponent plays, and draws are left out of the
        decisive win rate."""
        registry = ModelRegistry(tmp_path / "registry")
        for seed in range(2):
            add_sb3_model(registry, seed=seed)
        server = FakeTrainingServer()
        real_env = model_cli.SteppedVecEnv
        envs: list[SteppedVecEnv] = []

        class KillingEnv(real_env):
            def step_wait(self) -> Any:
                # Room 0 wins its only episode; the others reach the limit.
                if len(server.step_requests()) == 2:
                    server.kill_opponent(0)
                return super().step_wait()

        def env_on_fake_server(*args: Any, **kwargs: Any) -> object:
            envs.append(KillingEnv(*args, transport=server.transport, **kwargs))
            return envs[0]

        monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)
        result = runner.invoke(
            app,
            [
                "model",
                "evaluate",
                "ppo_gen_001",
                "--opponent",
                "ppo_gen_000",
                "--registry",
                str(registry.registry_path),
                "--episodes",
                "3",
                "--max-steps",
                "5",
            ],
        )

        assert result.exit_code == 0, result.stdout
        assert "Opponent: ppo_gen_000\n" in result.stdout
        table = result.stdout.split("Evaluation Results")[1]
        assert _row(table, "│ Win Rate  ").split()[-2] == "0.333"
        assert _row(table, "│ Decisive Win Rate  ").split()[-2] == "1.000"
        interval = _row(table, "│ Decisive Win Rate 95% CI").split()
        assert interval[-4:-1] == ["0.207", "to", "1.000"]
        opponent = envs[0].opponent
        assert isinstance(opponent, ModelOpponent)
        assert opponent.model_id(0) == "ppo_gen_000"

    def test_evaluate_takes_room_settings(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """#423: --config's room settings create the rooms."""
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry)
        config = tmp_path / "training.yaml"
        config.write_text(
            "game: toy\ngame_config:\n  room_name: T\n  map_types: [vale, arena]\n",
            encoding="utf-8",
        )
        server = FakeTrainingServer()
        TestEvaluateCommand._record_envs(monkeypatch, server)
        result = TestEvaluateCommand._evaluate(
            model_id, registry.registry_path, "--config", str(config)
        )
        assert result.exit_code == 0, result.stdout
        output = " ".join(result.stdout.split())
        assert "Room settings: maps vale, arena" in output
        creates = [body for path, body in server.requests if path == "/api/createGame"]
        assert [body["mapType"] for body in creates] == ["vale", "arena"]

    def test_evaluate_with_a_bad_config_fails(self, tmp_path: Path) -> None:
        config = tmp_path / "training.yaml"
        config.write_text(
            "game_config:\n  room_name: T\n  map_type: a\n  map_types: [b]\n",
            encoding="utf-8",
        )
        result = runner.invoke(
            app, ["model", "evaluate", "ppo_gen_000", "--config", str(config)]
        )
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert "map_type and map_types: set one of them" in output

    def test_evaluate_native_model_fails(self, mixed_registry: Path) -> None:
        result = runner.invoke(
            app,
            ["model", "evaluate", "ppo_gen_000", "--registry", str(mixed_registry)],
        )
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert "predates the SB3 format" in output


class TestEvaluateCommand:
    """`bot model evaluate` plays each model at its decision interval."""

    @staticmethod
    def _record_envs(
        monkeypatch: pytest.MonkeyPatch, server: FakeTrainingServer | None = None
    ) -> list[SteppedVecEnv]:
        server = server or FakeTrainingServer()
        real_env = model_cli.SteppedVecEnv
        envs: list[SteppedVecEnv] = []

        def env_on_fake_server(*args: Any, **kwargs: Any) -> object:
            envs.append(real_env(*args, transport=server.transport, **kwargs))
            return envs[-1]

        monkeypatch.setattr(model_cli, "SteppedVecEnv", env_on_fake_server)
        return envs

    @staticmethod
    def _evaluate(target: str, registry: Path, *options: str) -> Result:
        return runner.invoke(
            app,
            [
                "model",
                "evaluate",
                target,
                "--registry",
                str(registry),
                "--episodes",
                "2",
                "--max-steps",
                "3",
                *options,
            ],
        )

    def test_decision_steps_from_model(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """AC2.5: a 12-tick model plays 3 decision steps at --ticks-per-step 4 and
        is refused at 8; a checkpoint plays at --decision-steps, default 1."""
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry, decision_ticks=12)
        envs = self._record_envs(monkeypatch)

        result = self._evaluate(
            model_id, registry.registry_path, "--ticks-per-step", "4"
        )
        assert result.exit_code == 0, result.stdout
        assert "Decision interval: 240 ms (3 x 4 ticks)" in result.stdout
        assert [(e.ticks_per_step, e.decision_steps) for e in envs] == [(4, 3)]

        result = self._evaluate(
            model_id, registry.registry_path, "--ticks-per-step", "8"
        )
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert f"Model '{model_id}' decides every 12 ticks" in output
        assert "not a multiple of the rooms' 8 ticks per step" in output
        assert len(envs) == 1

        checkpoint = tmp_path / "checkpoint_0.zip"
        PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu").save(checkpoint)
        result = self._evaluate(str(checkpoint), registry.registry_path)
        assert result.exit_code == 0, result.stdout
        assert "Decision interval: 80 ms (1 x 4 ticks)" in result.stdout
        result = self._evaluate(
            str(checkpoint), registry.registry_path, "--decision-steps", "3"
        )
        assert result.exit_code == 0, result.stdout
        assert "Decision interval: 240 ms (3 x 4 ticks)" in result.stdout
        assert [e.decision_steps for e in envs[1:]] == [1, 3]

    def test_decision_steps_refused_for_a_registry_model(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry)
        envs = self._record_envs(monkeypatch)
        result = self._evaluate(
            model_id, registry.registry_path, "--decision-steps", "2"
        )
        assert result.exit_code == 1
        assert "--decision-steps is for a checkpoint path" in " ".join(
            result.stdout.split()
        )
        assert envs == []

    def test_checkpoint_decision_past_one_second_refused(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        checkpoint = tmp_path / "checkpoint_0.zip"
        PPO("MlpPolicy", DummyVecEnv([toy_env]), device="cpu").save(checkpoint)
        envs = self._record_envs(monkeypatch)
        result = self._evaluate(
            str(checkpoint), tmp_path / "registry", "--decision-steps", "13"
        )
        assert result.exit_code == 1
        assert "every 52 ticks" in " ".join(result.stdout.split())
        assert envs == []

    def test_opponent_model_interval_must_fit_the_step(
        self, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """An --opponent model whose interval the step does not divide is refused,
        naming the model and both values; one that fits plays at its own."""
        registry = ModelRegistry(tmp_path / "registry")
        learner = add_sb3_model(registry)
        six = add_sb3_model(registry, decision_ticks=6)
        twelve = add_sb3_model(registry, decision_ticks=12)
        server = FakeTrainingServer()
        self._record_envs(monkeypatch, server)
        result = self._evaluate(learner, registry.registry_path, "--opponent", six)
        assert result.exit_code == 1
        output = " ".join(result.stdout.split())
        assert f"'{six}' decides every 6 ticks" in output
        assert "4 ticks per step" in output

        result = self._evaluate(learner, registry.registry_path, "--opponent", twelve)
        assert result.exit_code == 0, result.stdout
        # Two rooms of one 3-step episode each: the 12-tick model decides on the
        # first server step only, and sends nothing on the other two.
        for room in server.rooms:
            received = room.received_actions
            assert len(received) == 3
            assert all(room.opponent_id not in actions for actions in received[1:])
        assert any(
            room.opponent_id in room.received_actions[0] for room in server.rooms
        )


@pytest.mark.usefixtures("wide_console")
class TestModelCopy:
    """`bot model copy` between two registries."""

    @staticmethod
    def _copy(model_id: str, source: Path, target: Path) -> Result:
        return runner.invoke(
            app,
            [
                "model",
                "copy",
                model_id,
                "--registry",
                str(source),
                "--to",
                str(target),
            ],
        )

    def test_copy_keeps_the_metadata_and_the_other_models(self, tmp_path: Path) -> None:
        """AC2.5: the copy's metadata is the original's, and it loads."""
        source = ModelRegistry(tmp_path / "source")
        target = ModelRegistry(tmp_path / "target")
        kept = add_sb3_model(target)
        kept_metadata = target.get_metadata(kept)
        add_sb3_model(source)
        model_id = add_sb3_model(source, seed=1, total_timesteps=2048)

        result = self._copy(model_id, source.registry_path, target.registry_path)

        assert result.exit_code == 0, result.output
        original, metadata = source.get_sb3_model(model_id, device="cpu")
        copy, copied_metadata = target.get_sb3_model(model_id, device="cpu")
        assert copied_metadata == metadata
        assert target.list_models() == [kept_metadata, metadata]
        target.get_sb3_model(kept, device="cpu")
        for name, weights in original.policy.state_dict().items():
            assert torch.equal(copy.policy.state_dict()[name], weights)

    def test_copy_replaces_no_model(self, tmp_path: Path) -> None:
        source = ModelRegistry(tmp_path / "source")
        target = ModelRegistry(tmp_path / "target")
        model_id = add_sb3_model(source)
        assert add_sb3_model(target, seed=1) == model_id
        before = target.get_metadata(model_id)

        result = self._copy(model_id, source.registry_path, target.registry_path)

        assert result.exit_code == 1
        assert "already exists" in result.output
        assert target.get_metadata(model_id) == before

    def test_copy_of_an_unknown_model(self, tmp_path: Path) -> None:
        result = self._copy("ppo_gen_007", tmp_path / "source", tmp_path / "target")
        assert result.exit_code == 1
        assert "not found" in result.output

    def test_copy_of_a_model_without_its_file(self, tmp_path: Path) -> None:
        source = ModelRegistry(tmp_path / "source")
        target = ModelRegistry(tmp_path / "target")
        model_id = add_sb3_model(source)
        (source.registry_path / "models" / model_id / "model.zip").unlink()

        result = self._copy(model_id, source.registry_path, target.registry_path)

        assert result.exit_code == 1
        assert "is missing" in result.output
        assert target.list_models() == []
        assert list(target.registry_path.glob("models/*")) == []

    @pytest.mark.parametrize(
        "update",
        [
            {"checkpoint_path": "models/../../outside/model.zip"},
            {"model_id": "../../outside"},
        ],
    )
    def test_copy_stays_in_the_target(
        self, tmp_path: Path, update: dict[str, str]
    ) -> None:
        source = ModelRegistry(tmp_path / "source")
        target = ModelRegistry(tmp_path / "target")
        model_id = add_sb3_model(source)
        metadata = source.get_metadata(model_id).model_copy(update=update)
        metadata_path = source.registry_path / "models" / model_id / "metadata.json"
        metadata_path.write_text(metadata.model_dump_json(), encoding="utf-8")
        # The file is there, so only the check of the path refuses it
        (tmp_path / "outside").mkdir()
        (tmp_path / "outside" / "model.zip").touch()

        result = self._copy(model_id, source.registry_path, target.registry_path)

        assert result.exit_code == 1
        assert "The metadata of model" in result.output
        assert list(target.registry_path.glob("models/*")) == []

    @pytest.mark.parametrize(
        ("owner", "function"),
        [(shutil, "copyfile"), (StorageBackend, "save_metadata")],
    )
    def test_failed_copy_leaves_nothing(
        self,
        tmp_path: Path,
        monkeypatch: pytest.MonkeyPatch,
        owner: object,
        function: str,
    ) -> None:
        source = ModelRegistry(tmp_path / "source")
        target = ModelRegistry(tmp_path / "target")
        model_id = add_sb3_model(source)

        def fail(*_: object) -> None:
            raise OSError("disk full")

        monkeypatch.setattr(owner, function, fail)
        result = self._copy(model_id, source.registry_path, target.registry_path)

        assert result.exit_code == 1
        assert "disk full" in result.output
        assert target.list_models() == []
        assert list(target.registry_path.glob("models/*")) == []


@pytest.mark.usefixtures("wide_console")
class TestQuestModels:
    """Models of the quest in the `bot model` commands (issue #22)."""

    @pytest.fixture
    def registry(self, tmp_path: Path) -> ModelRegistry:
        """ppo_gen_000 of the toy game, and ppo_gen_001 of the quest."""
        registry = ModelRegistry(tmp_path / "registry")
        add_sb3_model(registry)
        add_quest_model(registry, ("brute",), decision_ticks=8)
        return registry

    @pytest.fixture
    def server(self, monkeypatch: pytest.MonkeyPatch) -> FakeQuestServer:
        """Every env of the commands is on it, so its requests are all there are."""
        server = FakeQuestServer()
        real_init = SteppedVecEnv.__init__

        def init(self: SteppedVecEnv, *args: Any, **kwargs: Any) -> None:
            kwargs["transport"] = server.transport
            real_init(self, *args, **kwargs)

        monkeypatch.setattr(SteppedVecEnv, "__init__", init)
        return server

    @staticmethod
    def _model(registry: ModelRegistry, *arguments: str) -> Result:
        return runner.invoke(
            app, ["model", *arguments, "--registry", str(registry.registry_path)]
        )

    def _evaluate(self, registry: ModelRegistry, *arguments: str) -> Result:
        options = ["--episodes", "2", "--max-steps", "4", "--seed", "1"]
        return self._model(registry, "evaluate", *arguments, *options)

    def test_list_and_show_the_game(self, registry: ModelRegistry) -> None:
        listed = self._model(registry, "list").stdout
        assert "quest" in _row(listed, "ppo_gen_001")
        assert "toy" in _row(listed, "ppo_gen_000")
        shown = self._model(registry, "show", "ppo_gen_001").stdout
        assert "Game: quest (brute)" in shown

    def test_evaluates_with_its_own_game(
        self, registry: ModelRegistry, server: FakeQuestServer
    ) -> None:
        """Its kinds play, against a party."""
        result = self._evaluate(registry, "ppo_gen_001", "-o", "scripted_hero")
        assert result.exit_code == 0, result.stdout
        assert "Opponent: scripted_hero x2" in result.stdout
        assert "160 ms (2 x 4 ticks)" in result.stdout
        table = result.stdout.split("Evaluation Results")[1]
        assert _row(table, "Avg Damage").split()[-2] == "0.0"
        assert _row(table, "│ Draws").split()[-2] == "2"
        played = [
            actor
            for body in server.step_requests()
            for room in body["rooms"]
            for actor in room.get("actions", {})
            if actor.startswith("enemy")
        ]
        assert set(played) == {BRUTE}

    def test_evaluates_a_checkpoint_with_its_own_game(
        self, registry: ModelRegistry, server: FakeQuestServer, tmp_path: Path
    ) -> None:
        """A checkpoint's game is the one with its spaces, and --config has its kinds."""
        config = tmp_path / "quest.yaml"
        OrchestratorConfig(game="quest", enemy_kinds=["archer"]).to_yaml(config)
        checkpoint = str(registry.registry_path / "models/ppo_gen_001/model.zip")
        result = self._evaluate(registry, checkpoint, "--config", str(config))
        assert result.exit_code == 0, result.stdout
        assert "Game: quest" in result.stdout
        assert ARCHER in server.step_requests()[1]["rooms"][0]["actions"]

    @pytest.mark.parametrize(
        ("arguments", "message"),
        [
            (["ppo_gen_001", "-o", "ppo_gen_000"], "stationary or scripted_hero"),
            (["ppo_gen_001", "-o", "self_play"], "stationary or scripted_hero"),
            (["ppo_gen_001", "--num-opponents", "3"], "has 2 heroes"),
            (["ppo_gen_001", "--ticks-per-step", "8", "-c", "TOY"], "toy"),
            (
                ["ppo_gen_000", "-o", "ppo_gen_001"],
                "is of game: quest, not of game: toy",
            ),
            (["ppo_gen_000", "-c", "QUEST"], "game: toy, not of game: quest"),
        ],
    )
    def test_evaluate_refuses_the_other_game(
        self,
        registry: ModelRegistry,
        server: FakeQuestServer,
        tmp_path: Path,
        arguments: list[str],
        message: str,
    ) -> None:
        """AC3.3 and AC3.5: an error, and no room."""
        for name in ("toy", "quest"):
            values = OrchestratorConfig.from_dict({"game": name})
            values.to_yaml(tmp_path / name.upper())
        arguments = [
            str(tmp_path / a) if a in ("TOY", "QUEST") else a for a in arguments
        ]
        result = self._evaluate(registry, *arguments)
        assert result.exit_code == 1, result.stdout
        assert re.search(message, " ".join(result.stdout.split())), result.stdout
        assert server.requests == []

    def test_evaluate_refuses_a_long_decision_interval(
        self, registry: ModelRegistry, server: FakeQuestServer
    ) -> None:
        checkpoint = str(registry.registry_path / "models/ppo_gen_001/model.zip")
        result = self._evaluate(registry, checkpoint, "--decision-steps", "6")
        assert result.exit_code == 1
        assert "400 ms" in result.stdout
        assert server.requests == []

    @pytest.mark.parametrize("game", ["archery", None])
    @pytest.mark.parametrize(
        "arguments",
        [
            ["show", "ppo_gen_000"],
            ["evaluate", "ppo_gen_000"],
            ["evaluate", "ppo_gen_002", "-o", "ppo_gen_000"],
            ["compare", "ppo_gen_000", "ppo_gen_002"],
        ],
    )
    def test_model_of_the_removed_game_is_refused(
        self,
        registry: ModelRegistry,
        server: FakeQuestServer,
        game: str | None,
        arguments: list[str],
    ) -> None:
        """AC2.4 of #27: a model with `game: archery`, or without a game as its first
        ones are, is refused by name of the game, and no room is created."""
        add_sb3_model(registry)
        file = registry.registry_path / "models" / "ppo_gen_000" / "metadata.json"
        metadata = json.loads(file.read_text(encoding="utf-8"))
        del metadata["game"]
        if game is not None:
            metadata["game"] = game
        file.write_text(json.dumps(metadata), encoding="utf-8")

        result = self._model(registry, *arguments)

        assert result.exit_code == 1, result.stdout
        output = " ".join(result.stdout.split())
        assert "game: archery has been removed" in output
        assert server.requests == []
