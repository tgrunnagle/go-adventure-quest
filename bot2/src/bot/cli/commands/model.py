"""Model subcommands for managing trained models."""

from __future__ import annotations

from pathlib import Path
from typing import Annotated, Any

import typer
from rich.markup import escape
from rich.table import Table
from stable_baselines3 import PPO

from bot.adapter import GameAdapter
from bot.cli.utils.output import (
    console,
    create_model_detail_panel,
    create_model_table,
    print_error,
    print_success,
)
from bot.client.http_client import DEFAULT_HTTP_URL
from bot.game import DEFAULT_GAME, GameName, game_named
from bot.game.quest import Quest
from bot.game.quest.party import PARTY_SIZE
from bot.gym.opponents import OPPONENT_STAGES, Opponent, make_opponent
from bot.gym.quest_env import QUEST_OPPONENTS, quest_env
from bot.gym.stepped_env import SteppedVecEnv
from bot.models import DEFAULT_TICKS_PER_STEP, MAX_TICKS_PER_STEP, TICK_MS, RoomSettings
from bot.training.opponent_pool import (
    DecisionIntervalError,
    FrozenPolicies,
    fits_step,
    fixed_model_opponent,
)
from bot.training.orchestrator import is_sb3_checkpoint
from bot.training.orchestrator_config import OrchestratorConfig
from bot.training.policy_rollout import (
    PolicyEvaluation,
    run_policy_episodes,
)
from bot.training.registry import (
    ModelNotFoundError,
    ModelRegistry,
    check_checkpoint_spaces,
    check_model_game,
)
from bot.training.registry.model_metadata import seats_label

app = typer.Typer(no_args_is_help=True)

DEFAULT_REGISTRY_PATH = "./model_registry"
MAX_OPPONENTS = 3
"""The most opponents a model is evaluated against at once."""


def get_registry(registry_path: str) -> ModelRegistry:
    """Get or create the model registry."""
    path = Path(registry_path)
    if not path.exists():
        path.mkdir(parents=True, exist_ok=True)
    return ModelRegistry(registry_path)


@app.command("list")
def list_models(
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
    generation: Annotated[
        int | None,
        typer.Option("--generation", "-g", help="Filter by generation"),
    ] = None,
    best: Annotated[
        bool,
        typer.Option("--best", "-b", help="Show only the best model"),
    ] = False,
    latest: Annotated[
        bool,
        typer.Option("--latest", "-l", help="Show only the latest model"),
    ] = False,
) -> None:
    """List registered models in the registry.

    Shows all trained models with their performance metrics.
    Use filters to narrow down the list.

    Examples:
        uv run python -m bot.cli model list
        uv run python -m bot.cli model list --generation 3
        uv run python -m bot.cli model list --best
    """
    try:
        registry = get_registry(registry_path)
    except Exception as e:
        print_error(f"Failed to open registry: {e}")
        raise typer.Exit(1)

    # --best and --latest select from metadata alone, so they show entries of
    # every format without loading weights.
    if best or latest:
        metadata = (
            registry.get_best_metadata() if best else registry.get_latest_metadata()
        )
        if metadata is None:
            console.print("No models in registry")
            return
        console.print(create_model_detail_panel(metadata))
        return

    models = registry.list_models()

    if not models:
        console.print("No models in registry")
        return

    if generation is not None:
        models = [m for m in models if m.generation == generation]
        if not models:
            console.print(f"No models found for generation {generation}")
            return

    console.print(create_model_table(models))


@app.command("show")
def show_model(
    model_id: Annotated[
        str,
        typer.Argument(help="Model ID to show details for"),
    ],
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
) -> None:
    """Show detailed information about a specific model.

    Examples:
        uv run python -m bot.cli model show ppo_gen_003
    """
    try:
        registry = get_registry(registry_path)
        metadata = registry.get_metadata(model_id)
        console.print(create_model_detail_panel(metadata))
    except ModelNotFoundError:
        print_error(f"Model '{model_id}' not found in registry")
        raise typer.Exit(1)
    except Exception as e:
        print_error(f"Failed to load model: {e}")
        raise typer.Exit(1)


@app.command("compare")
def compare_models(
    model_a: Annotated[
        str,
        typer.Argument(help="First model ID"),
    ],
    model_b: Annotated[
        str,
        typer.Argument(help="Second model ID"),
    ],
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
) -> None:
    """Compare two models based on their metrics.

    Examples:
        uv run python -m bot.cli model compare ppo_gen_002 ppo_gen_003
    """
    try:
        registry = get_registry(registry_path)
        meta_a = registry.get_metadata(model_a)
        meta_b = registry.get_metadata(model_b)
    except (ModelNotFoundError, ValueError) as e:
        print_error(str(e))
        raise typer.Exit(1)

    # Create comparison table
    from rich.table import Table

    table = Table(title=f"Model Comparison: {model_a} vs {model_b}")
    table.add_column("Metric", style="bold")
    table.add_column(model_a, justify="right", style="cyan")
    table.add_column(model_b, justify="right", style="magenta")
    table.add_column("Winner", justify="center")

    metrics = [
        ("Generation", "generation", lambda x: str(x)),
        ("K/D Ratio", "kills_deaths_ratio", lambda x: f"{x:.3f}"),
        ("Win Rate", "win_rate", lambda x: f"{x:.1%}"),
        ("Avg Reward", "average_reward", lambda x: f"{x:.2f}"),
        ("Avg Kills", "average_kills", lambda x: f"{x:.2f}"),
        ("Avg Deaths", "average_deaths", lambda x: f"{x:.2f}"),
        ("Timesteps", "total_timesteps", lambda x: f"{x:,}"),
    ]

    for label, attr, fmt in metrics:
        if attr == "generation":
            val_a = getattr(meta_a, attr)
            val_b = getattr(meta_b, attr)
        else:
            val_a = getattr(meta_a.training_metrics, attr)
            val_b = getattr(meta_b.training_metrics, attr)

        # Determine winner (higher is better except for deaths)
        if attr == "average_deaths":
            winner = model_a if val_a < val_b else (model_b if val_b < val_a else "-")
        elif attr in ("generation", "total_timesteps"):
            winner = "-"
        else:
            winner = model_a if val_a > val_b else (model_b if val_b > val_a else "-")

        # Color the winner
        if winner == model_a:
            winner = f"[cyan]{winner}[/cyan]"
        elif winner == model_b:
            winner = f"[magenta]{winner}[/magenta]"

        table.add_row(label, fmt(val_a), fmt(val_b), winner)

    console.print(table)

    # Overall comparison
    is_a_better = registry.is_better_than(model_a, model_b)
    if is_a_better:
        console.print(f"\n[cyan]{model_a}[/cyan] is better overall (higher K/D ratio)")
    else:
        console.print(
            f"\n[magenta]{model_b}[/magenta] is better overall (higher K/D ratio)"
        )


def _evaluation_opponent(
    opponent: str, registry_path: str, game: GameAdapter, ticks_per_step: int
) -> Opponent:
    """The opponent a stage or a registry model's ID names, or exit.

    A model plays at its own decision interval, so one whose interval is not a
    multiple of ticks_per_step is refused.
    """
    if opponent in OPPONENT_STAGES:
        return make_opponent(opponent)
    try:
        policies = FrozenPolicies(get_registry(registry_path), "cpu", game.name)
        return fixed_model_opponent(policies, opponent, game, ticks_per_step)
    except ModelNotFoundError:
        print_error(
            f"Unknown opponent '{opponent}': choose one of "
            f"{', '.join(OPPONENT_STAGES)}, or the ID of a model in the registry"
        )
        raise typer.Exit(1)
    except Exception as e:
        print_error(f"Failed to load opponent '{opponent}': {e}")
        raise typer.Exit(1)


def _evaluation_config(config_path: Path | None) -> OrchestratorConfig | None:
    """--config's training configuration, if given, or exit."""
    if config_path is None:
        return None
    try:
        return OrchestratorConfig.from_yaml(config_path)
    except Exception as e:
        print_error(f"Cannot read the room settings of {config_path}: {e}")
        raise typer.Exit(1) from None


def _model_game(model_id: str, registry_path: str) -> GameName:
    """The game of the model that `model evaluate` names, a registry model or a
    checkpoint. One that cannot be read counts as one of the default game: loading it
    says why."""
    try:
        if Path(model_id).is_file():
            return check_checkpoint_spaces(model_id)
        return get_registry(registry_path).get_metadata(model_id).game
    except Exception:
        return DEFAULT_GAME


def _evaluation_rooms(config: OrchestratorConfig | None) -> RoomSettings:
    """What the rooms are created with: as --config's training configuration says, or
    on the default map."""
    return RoomSettings() if config is None else config.room_settings


def _quest_evaluation_env(
    game: Quest,
    server_url: str,
    seats: list[str],
    num_opponents: int | None,
    settings: dict[str, Any],
) -> SteppedVecEnv:
    """The rooms a model of the quest is evaluated in, against a party that --opponent
    names, or exit."""
    if num_opponents is not None:
        print_error(f"--num-opponents: a party of the quest has {PARTY_SIZE} heroes")
        raise typer.Exit(1)
    if len(seats) != 1 or seats[0] not in QUEST_OPPONENTS:
        print_error(
            f"--opponent {','.join(seats)}: a model of game: {game.name} is "
            f"evaluated against {' or '.join(QUEST_OPPONENTS)}"
        )
        raise typer.Exit(1)
    try:
        return quest_env(game, http_url=server_url, opponent=seats[0], **settings)
    except ValueError as e:
        print_error(str(e))
        raise typer.Exit(1)


def _evaluation_table(result: PolicyEvaluation) -> Table:
    """The results of `model evaluate`."""
    metrics = result.summary()
    table = Table(title="Evaluation Results")
    table.add_column("Metric", style="bold")
    table.add_column("Value", justify="right", style="cyan")

    table.add_row("Episodes", str(metrics["episodes"]))
    table.add_row("Wins", str(metrics["wins"]))
    table.add_row("Losses", str(metrics["losses"]))
    table.add_row("Draws", str(metrics["draws"]))
    table.add_row("Win Rate", f"{metrics['win_rate']:.3f}")
    table.add_row(
        "Win Rate 95% CI",
        f"{metrics['win_rate_low']:.3f} to {metrics['win_rate_high']:.3f}",
    )
    table.add_row("Decisive Win Rate", f"{metrics['decisive_win_rate']:.3f}")
    table.add_row(
        "Decisive Win Rate 95% CI",
        f"{metrics['decisive_win_rate_low']:.3f} to "
        f"{metrics['decisive_win_rate_high']:.3f}",
    )
    table.add_row("Avg Damage", f"{result.play_counts().avg_damage:.1f}")
    table.add_row("Kills", str(metrics["total_kills"]))
    table.add_row("Deaths", str(metrics["total_deaths"]))
    table.add_row("Avg Kills", f"{metrics['avg_kills']:.2f}")
    table.add_row("Avg Deaths", f"{metrics['avg_deaths']:.2f}")
    table.add_row("K/D Ratio", f"{metrics['kd_ratio']:.2f}")
    table.add_row("Avg Reward", f"{metrics['avg_reward']:.2f}")
    table.add_row("Std Reward", f"{metrics['std_reward']:.2f}")
    table.add_row("Avg Episode Length", f"{metrics['avg_length']:.1f}")
    return table


def _opponent_seats(opponent: str, num_opponents: int | None) -> list[str]:
    """Who plays each opponent seat, from --opponent and --num-opponents, or exit."""
    names = [name.strip() for name in opponent.split(",")]
    if any(not name for name in names):
        print_error(f"--opponent has an empty name: '{opponent}'")
        raise typer.Exit(1)
    if len(names) == 1:
        return names * (num_opponents or 1)
    if len(names) > MAX_OPPONENTS:
        print_error(
            f"--opponent names {len(names)} opponents, at most {MAX_OPPONENTS} fit"
        )
        raise typer.Exit(1)
    if num_opponents is not None and num_opponents != len(names):
        print_error(
            f"--opponent names {len(names)} opponents but --num-opponents is "
            f"{num_opponents}"
        )
        raise typer.Exit(1)
    return names


def _model_decision_steps(
    model_id: str, decision_ticks: int, ticks_per_step: int, decision_steps: int | None
) -> int:
    """The server steps per decision a registry model plays at, or exit.

    It plays at the interval its metadata records, which ticks_per_step must
    divide; --decision-steps is for a checkpoint only.
    """
    if decision_steps is not None:
        print_error(
            f"--decision-steps is for a checkpoint path; {model_id} plays at the "
            f"interval it records, {decision_ticks} ticks"
        )
        raise typer.Exit(1)
    if not fits_step(decision_ticks, ticks_per_step):
        print_error(
            str(DecisionIntervalError(model_id, decision_ticks, ticks_per_step))
        )
        raise typer.Exit(1)
    return decision_ticks // ticks_per_step


def _checkpoint_decision_steps(decision_steps: int | None, ticks_per_step: int) -> int:
    """The server steps per decision a checkpoint plays at, or exit.

    Nothing records a checkpoint's interval, so it is --decision-steps (default
    1), whose decision may not exceed MAX_TICKS_PER_STEP ticks.
    """
    steps = decision_steps or 1
    if ticks_per_step * steps > MAX_TICKS_PER_STEP:
        print_error(
            f"--decision-steps {steps} at --ticks-per-step {ticks_per_step} is a "
            f"decision every {ticks_per_step * steps} ticks, above the "
            f"{MAX_TICKS_PER_STEP} (1 s) a model can be trained at"
        )
        raise typer.Exit(1)
    return steps


@app.command("evaluate")
def evaluate_model(
    model_id: Annotated[
        str,
        typer.Argument(
            help="Model ID to evaluate, or the path of an SB3 checkpoint (.zip)"
        ),
    ],
    episodes: Annotated[
        int,
        typer.Option("--episodes", "-e", min=1, help="Number of evaluation episodes"),
    ] = 100,
    server_url: Annotated[
        str,
        typer.Option(
            "--server",
            "-s",
            help="Game server URL (the server needs TRAINING_STEP_API_ENABLED=true)",
        ),
    ] = DEFAULT_HTTP_URL,
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
    max_steps: Annotated[
        int,
        typer.Option("--max-steps", min=1, help="Maximum server steps per episode"),
    ] = 750,
    ticks_per_step: Annotated[
        int,
        typer.Option(
            "--ticks-per-step",
            min=1,
            max=MAX_TICKS_PER_STEP,
            help="20 ms ticks per server step",
        ),
    ] = DEFAULT_TICKS_PER_STEP,
    decision_steps: Annotated[
        int | None,
        typer.Option(
            "--decision-steps",
            min=1,
            max=MAX_TICKS_PER_STEP,
            help="Server steps per decision of a checkpoint (default 1). A registry "
            "model plays at the interval it records, which --ticks-per-step must "
            "divide",
        ),
    ] = None,
    seed: Annotated[
        int | None,
        typer.Option(
            "--seed",
            min=0,
            help="Seed for the rooms, the opponent and the sampled actions",
        ),
    ] = None,
    opponent: Annotated[
        str,
        typer.Option(
            "--opponent",
            "-o",
            help=f"Opponent: {' or '.join(OPPONENT_STAGES)}, or a registry model's ID. "
            "A comma-separated list names one opponent per seat of a free-for-all, "
            "e.g. ppo_gen_001,ppo_gen_002. For a model of the quest: "
            f"{' or '.join(QUEST_OPPONENTS)}",
        ),
    ] = "stationary",
    num_opponents: Annotated[
        int | None,
        typer.Option(
            "--num-opponents",
            min=1,
            max=MAX_OPPONENTS,
            help="Opponents in each room (default: 1, or as many as --opponent "
            "lists). With more than one it is a free-for-all, which the last one "
            "standing wins",
        ),
    ] = None,
    num_envs: Annotated[
        int,
        typer.Option(
            "--num-envs",
            "-n",
            min=1,
            help="Evaluation rooms played together (episodes are shared evenly)",
        ),
    ] = 4,
    config_path: Annotated[
        Path | None,
        typer.Option(
            "--config",
            "-c",
            help="Training configuration whose room settings the rooms are created "
            "with (game_config: maps); default: the default map",
        ),
    ] = None,
) -> None:
    """Evaluate a model on the stepped environment against a stage or a model.

    Plays whole episodes, sampling actions from the policy. Prints the wins, losses
    and draws, the win rate and the decisive win rate (draws left out) with their 95%
    Wilson intervals, and the damage dealt, kills, deaths and rewards.

    A model of the quest plays an enemy against a party of heroes, on the arena
    unless --config names another map. A checkpoint plays the kinds of enemies
    that --config names, every one that can learn without it.

    --config takes the room settings of a training configuration of the model's
    game, so a model is evaluated on the maps it trained on.

    A registry model plays at the decision interval its metadata records, in
    steps of --ticks-per-step, which must divide it; a checkpoint plays every
    --decision-steps server steps. Opponent models play at their own intervals.
    The interval played at is printed.

    Examples:
        uv run python -m bot.cli model evaluate ppo_gen_003 --opponent scripted_hero --episodes 100
        uv run python -m bot.cli model evaluate ppo_gen_003 --opponent scripted_hero --config config/quest.yaml
        uv run python -m bot.cli model evaluate .training_runs/abc123/checkpoints/checkpoint_2000000.zip --opponent scripted_hero --decision-steps 2
    """
    config = _evaluation_config(config_path)
    seats = _opponent_seats(opponent, num_opponents)
    game = _model_game(model_id, registry_path)
    adapter = game_named(game)
    players = (
        []
        if isinstance(adapter, Quest)
        else [
            _evaluation_opponent(name, registry_path, adapter, ticks_per_step)
            for name in seats
        ]
    )

    checkpoint = Path(model_id)
    enemy_kinds = None if config is None else config.enemy_kinds
    try:
        if checkpoint.is_file():
            if not is_sb3_checkpoint(checkpoint):
                print_error(
                    f"Checkpoint {checkpoint} predates the SB3 format and cannot "
                    "be evaluated"
                )
                raise typer.Exit(1)
            steps_per_decision = _checkpoint_decision_steps(
                decision_steps, ticks_per_step
            )
            check_checkpoint_spaces(checkpoint, game)
            model = PPO.load(checkpoint, device="cpu", seed=seed)
        elif checkpoint.suffix == ".zip" or "/" in model_id or "\\" in model_id:
            # Model IDs hold neither, so this was meant as a path.
            print_error(f"Checkpoint not found: {model_id}")
            raise typer.Exit(1)
        else:
            registry = get_registry(registry_path)
            model, metadata = registry.get_sb3_model(model_id, device="cpu", seed=seed)
            enemy_kinds = metadata.enemy_kinds
            steps_per_decision = _model_decision_steps(
                model_id, metadata.decision_ticks, ticks_per_step, decision_steps
            )
        if config is not None:
            check_model_game(f"'{model_id}'", game, config.game)
    except typer.Exit:
        raise
    except ModelNotFoundError:
        print_error(f"Model '{model_id}' not found in registry")
        raise typer.Exit(1)
    except Exception as e:
        print_error(f"Failed to load model: {e}")
        raise typer.Exit(1)

    settings: dict[str, Any] = {
        "num_envs": min(num_envs, episodes),
        "seed": seed,
        "ticks_per_step": ticks_per_step,
        "decision_steps": steps_per_decision,
        "max_episode_steps": max_steps,
        "room_settings": _evaluation_rooms(config),
        "room_name_prefix": "Evaluation",
    }
    if isinstance(adapter, Quest):
        env = _quest_evaluation_env(
            Quest(enemy_kinds), server_url, seats, num_opponents, settings
        )
        seats = seats * PARTY_SIZE
    else:
        env = SteppedVecEnv(
            http_url=server_url,
            game=adapter,
            opponent=players[0],
            extra_opponents=players[1:],
            player_name="EvalBot",
            **settings,
        )

    console.print(f"[bold]Evaluating:[/bold] {model_id}")
    console.print(f"[bold]Game:[/bold] {game}")
    console.print(f"[bold]Steps trained:[/bold] {model.num_timesteps:,}")
    console.print(
        f"[bold]Decision interval:[/bold] "
        f"{TICK_MS * ticks_per_step * steps_per_decision} ms "
        f"({steps_per_decision} x {ticks_per_step} ticks)"
    )
    console.print(f"[bold]Opponent:[/bold] {seats_label(seats)}")
    console.print(f"[bold]Room settings:[/bold] {settings['room_settings'].describe()}")
    console.print(f"[bold]Episodes:[/bold] {episodes}")
    console.print()

    try:
        with console.status("[cyan]Running evaluation..."):
            result = run_policy_episodes(model, env, episodes)
    except Exception as e:
        print_error(f"Evaluation failed: {e}")
        raise typer.Exit(1)
    finally:
        env.close()

    console.print(_evaluation_table(result))


@app.command("delete")
def delete_model(
    model_id: Annotated[
        str,
        typer.Argument(help="Model ID to delete"),
    ],
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
    force: Annotated[
        bool,
        typer.Option("--force", "-f", help="Skip confirmation"),
    ] = False,
) -> None:
    """Delete a model from the registry.

    Examples:
        uv run python -m bot.cli model delete ppo_gen_000
        uv run python -m bot.cli model delete ppo_gen_000 --force
    """
    try:
        registry = get_registry(registry_path)
        metadata = registry.get_metadata(model_id)
        details = (
            f"[bold]Generation:[/bold] {metadata.generation}\n[bold]K/D Ratio:[/bold] "
            f"{metadata.training_metrics.kills_deaths_ratio:.2f}"
        )
    except ModelNotFoundError:
        print_error(f"Model '{model_id}' not found in registry")
        raise typer.Exit(1)
    except ValueError as e:
        # Such as a model of a game that was removed, which can still be deleted
        details = f"Its metadata is refused: {escape(str(e))}"

    if not force:
        console.print(f"[bold]Model:[/bold] {model_id}")
        console.print(details)
        console.print()

        confirm = typer.confirm("Are you sure you want to delete this model?")
        if not confirm:
            console.print("Cancelled")
            return

    if registry.delete_model(model_id):
        print_success(f"Model '{model_id}' deleted")
    else:
        print_error(f"Failed to delete model '{model_id}'")
        raise typer.Exit(1)


@app.command("export")
def export_model(
    model_id: Annotated[
        str,
        typer.Argument(help="Model ID to export"),
    ],
    output: Annotated[
        Path,
        typer.Option("--output", "-o", help="Output file path"),
    ],
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
) -> None:
    """Export a model to a standalone checkpoint file.

    Examples:
        uv run python -m bot.cli model export ppo_gen_003 --output exported_model.zip
    """
    import shutil

    try:
        registry = get_registry(registry_path)
        metadata = registry.get_metadata(model_id)
    except ModelNotFoundError:
        print_error(f"Model '{model_id}' not found in registry")
        raise typer.Exit(1)
    except ValueError as e:
        print_error(f"Failed to load model: {e}")
        raise typer.Exit(1)

    # Get the checkpoint path from the registry
    source_path = Path(registry_path) / metadata.checkpoint_path

    if not source_path.exists():
        print_error(f"Checkpoint file not found: {source_path}")
        raise typer.Exit(1)

    # Copy to output location
    output.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source_path, output)

    print_success(f"Model exported to {output}")


@app.command("copy")
def copy_model(
    model_id: Annotated[
        str,
        typer.Argument(help="Model ID to copy"),
    ],
    target_path: Annotated[
        str,
        typer.Option("--to", "-t", help="Path to the registry to copy it to"),
    ],
    registry_path: Annotated[
        str,
        typer.Option("--registry", "-r", help="Path to model registry"),
    ] = DEFAULT_REGISTRY_PATH,
) -> None:
    """Copy a model to another registry, under the same ID.

    Examples:
        uv run python -m bot.cli model copy ppo_gen_003 --registry ./model_registry --to ./models
    """
    try:
        get_registry(registry_path).copy_model(model_id, get_registry(target_path))
    except ModelNotFoundError:
        print_error(f"Model '{model_id}' not found in registry")
        raise typer.Exit(1)
    except Exception as e:
        print_error(f"Failed to copy model: {e}")
        raise typer.Exit(1)

    print_success(f"Model '{model_id}' copied to {target_path}")
