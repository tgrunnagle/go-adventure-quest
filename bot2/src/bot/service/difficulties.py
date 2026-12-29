"""The difficulty map: which model plays each difficulty a game master can pick, if any."""

import logging
from collections.abc import Collection
from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, ValidationError

Difficulty = Literal["easy", "medium", "hard"]
"""The level of a bot player."""

DIFFICULTY_MAP_FILE = "difficulties.yaml"
"""The name of the map's file, in the directory of the model registry."""

# The backend refuses these ends in a requested name, and counts them in its length
# (botDifficultyMarks in http_handlers.go)
DIFFICULTY_MARKS: dict[Difficulty, str] = {
    "easy": " (E)",
    "medium": " (M)",
    "hard": " (H)",
}

logger = logging.getLogger(__name__)


class DifficultyMapError(ValueError):
    """The file of a difficulty map cannot be used."""


class _StrictModel(BaseModel):
    """Part of a difficulty map: no unknown key, and no value converted to its type."""

    model_config = ConfigDict(extra="forbid", strict=True, frozen=True)


class DifficultyEntry(_StrictModel):
    """A difficulty that a model of the registry plays."""

    model_id: str


class DifficultyMap(_StrictModel):
    """The model that plays each difficulty, None for a difficulty that nobody plays."""

    easy: DifficultyEntry | None = None
    medium: DifficultyEntry | None = None
    hard: DifficultyEntry | None = None

    def entries(self) -> dict[Difficulty, DifficultyEntry | None]:
        return {"easy": self.easy, "medium": self.medium, "hard": self.hard}


# For a service without a map file. It names no model, as there may be none
BUILT_IN_DIFFICULTY_MAP = DifficultyMap()


def load_difficulty_map(path: Path | None, model_ids: Collection[str]) -> DifficultyMap:
    """Read the difficulty map, or return the built-in one if there is no file.

    Args:
        path: The map's file; None for the built-in map
        model_ids: The models that loaded, the only ones an entry may name

    Raises:
        DifficultyMapError: If there is a file, but not of a valid map. The message
            names the file, and the difficulty if the error is in one
    """
    if path is None:
        logger.info("Difficulty map: built-in, as there is no model registry")
        return BUILT_IN_DIFFICULTY_MAP
    try:
        with open(path, encoding="utf-8") as f:
            difficulty_map = DifficultyMap.model_validate(yaml.safe_load(f))
    except FileNotFoundError:
        logger.info("Difficulty map: built-in, as there is no %s", path)
        return BUILT_IN_DIFFICULTY_MAP
    except ValidationError as e:
        problems = "; ".join(
            f"{_key(error['loc'])}: {error['msg']}" for error in e.errors()
        )
        raise DifficultyMapError(f"{path}: {problems}") from e
    except (OSError, yaml.YAMLError, ValueError) as e:
        raise DifficultyMapError(f"{path}: cannot be read: {e}") from e

    for difficulty, entry in difficulty_map.entries().items():
        if entry is not None and entry.model_id not in model_ids:
            raise DifficultyMapError(
                f"{path}: {difficulty}.model_id: Model '{entry.model_id}' is not loaded"
            )
    logger.info("Difficulty map: %s", path)
    return difficulty_map


def _key(loc: tuple[int | str, ...]) -> str:
    """Return the key in the file that a validation error is about."""
    return ".".join(str(part) for part in loc) or "the map"
