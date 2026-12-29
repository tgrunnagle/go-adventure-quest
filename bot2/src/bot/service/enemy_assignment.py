"""The model assignment: which model plays each kind of enemy in live games."""

import logging
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path
from typing import TYPE_CHECKING

import torch
import yaml

from bot.game import QUEST
from bot.game.quest.adapter import MAX_DECISION_TICKS
from bot.game.quest.kinds import ENEMY_KINDS, controllable_kinds
from bot.models import TICK_MS
from bot.training.registry import ModelMetadata, ModelNotFoundError, ModelRegistry

if TYPE_CHECKING:
    from stable_baselines3 import PPO

ENEMY_REGISTRY_DIR = "enemies"
"""The registry of the enemies' models, in the directory of the bots' registry. It is
one of its own, so that no bot can play these models."""

ASSIGNMENT_FILE = "assignment.yaml"
"""The name of the assignment's file, in the directory of the enemies' registry."""

logger = logging.getLogger(__name__)


class EnemyAssignmentError(ValueError):
    """The file of a model assignment cannot be used."""


@dataclass(frozen=True)
class EnemyModel:
    """A loaded model that plays enemies."""

    model_id: str
    model: "PPO"
    decision_interval_ms: int


def load_enemy_assignment(
    directory: Path | None, device: torch.device | str = "cpu"
) -> dict[str, EnemyModel]:
    """Read the model assignment and load its models.

    Args:
        directory: The enemies' registry, with the assignment in it; None for none
        device: Device to load the models onto

    Returns:
        The model of each kind that has one. Kinds of one model share it. Empty if there
        is no file

    Raises:
        EnemyAssignmentError: If there is a file, but not of a valid assignment. The
            message names the file, and the kind if the error is in its entry
    """
    if directory is None:
        logger.info("Enemy models: none, as there is no model registry")
        return {}
    path = directory / ASSIGNMENT_FILE
    model_ids = _read(path)
    loaded: dict[str, EnemyModel] = {}
    assignment: dict[str, EnemyModel] = {}
    for kind, model_id in model_ids.items():
        try:
            registry = _open_registry(directory)
            _check(registry.get_metadata(model_id), kind)
            if model_id not in loaded:
                model, metadata = registry.get_sb3_model(
                    model_id, device=device, game=QUEST
                )
                loaded[model_id] = EnemyModel(
                    model_id, model, metadata.decision_interval_ms
                )
        except Exception as e:
            # Whatever is wrong with a model, it must not leave its kind without one
            # unnoticed. The text of an error can have several lines
            raise EnemyAssignmentError(
                f"{path}: {kind}: {' '.join(str(e).split())}"
            ) from e
        assignment[kind] = loaded[model_id]
    logger.info(
        "Enemy models: %s",
        ", ".join(f"{kind}: {m.model_id}" for kind, m in assignment.items()) or "none",
    )
    return assignment


def _read(path: Path) -> dict[str, str]:
    """The model ID of each kind that the file names."""
    try:
        with open(path, encoding="utf-8") as f:
            entries = yaml.safe_load(f)
    except FileNotFoundError:
        return {}
    except (OSError, yaml.YAMLError, ValueError) as e:
        raise EnemyAssignmentError(f"{path}: cannot be read: {e}") from e
    if entries is None:
        return {}
    if not isinstance(entries, Mapping):
        raise EnemyAssignmentError(f"{path}: must map kinds of enemies to model IDs")
    for kind, model_id in entries.items():
        if kind not in ENEMY_KINDS:
            raise EnemyAssignmentError(
                f"{path}: {kind}: not a kind of enemy; "
                f"known: {', '.join(controllable_kinds())}"
            )
        if ENEMY_KINDS[kind].script_only:
            raise EnemyAssignmentError(
                f"{path}: {kind}: only follows a script, so no model can play it; "
                f"known: {', '.join(controllable_kinds())}"
            )
        if not isinstance(model_id, str):
            raise EnemyAssignmentError(f"{path}: {kind}: must be the ID of a model")
    return dict(entries)


def _open_registry(directory: Path) -> ModelRegistry:
    # Opening a registry creates one where there is none, which only hides the mistake
    if not (directory / "index.yaml").is_file():
        raise ModelNotFoundError(f"there is no model registry in {directory}")
    return ModelRegistry(directory)


def _check(metadata: ModelMetadata, kind: str) -> None:
    """Refuse a model that cannot play a kind.

    One that was trained on another kind can, if the two attack in the same way: a model
    sees what an enemy can do and not the name of its kind.

    Raises:
        ValueError: If it is of another game, has never played the mechanic of the kind's
            attack, or decides too rarely to keep control of an enemy
    """
    if metadata.game != QUEST:
        raise ValueError(
            f"model '{metadata.model_id}' plays {metadata.game}, not {QUEST}"
        )
    mechanic = ENEMY_KINDS[kind].attack.mechanic
    known = {
        ENEMY_KINDS[trained].attack.mechanic
        for trained in metadata.enemy_kinds or ()
        if trained in ENEMY_KINDS
    }
    if mechanic not in known:
        raise ValueError(
            f"model '{metadata.model_id}' does not know the attack mechanic "
            f"'{mechanic}', only: {', '.join(sorted(known)) or 'none'}"
        )
    if metadata.decision_ticks > MAX_DECISION_TICKS:
        raise ValueError(
            f"model '{metadata.model_id}' decides every "
            f"{metadata.decision_interval_ms} ms, and an enemy needs a decision at "
            f"least every {MAX_DECISION_TICKS * TICK_MS} ms"
        )
