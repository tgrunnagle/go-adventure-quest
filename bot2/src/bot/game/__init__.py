"""The games: everything about them that the training framework is not.

The modules here are the archery's, and `bot.game.quest` has the quest's. The framework
plays a game through its `GameAdapter`: `GAME` is the archery's, which is the default
everywhere, and `game_named` finds the one of a config or a model.
"""

from collections.abc import Sequence
from typing import Literal, get_args

from bot.adapter import GameAdapter
from bot.game.archery import Archery
from bot.game.quest import Quest

GameName = Literal["archery", "quest"]
"""A game that models are trained for, as a config and a model's metadata name it."""

ARCHERY: GameName = "archery"
QUEST: GameName = "quest"

GAME_NAMES: tuple[GameName, ...] = get_args(GameName)

GAME: GameAdapter = Archery()
"""The archery, the game of everything that names none."""


def game_named(name: str, enemy_kinds: Sequence[str] | None = None) -> GameAdapter:
    """The adapter of a game.

    Args:
        name: One of `GAME_NAMES`
        enemy_kinds: The kinds of enemies that learn in the quest, every one that can
            if None

    Raises:
        ValueError: If the game is unknown, or enemy_kinds is empty, names an unknown
            kind or is given for the archery
    """
    if name == QUEST:
        return Quest(enemy_kinds)
    if name != ARCHERY:
        raise ValueError(
            f"Unknown game {name!r}: choose one of {', '.join(GAME_NAMES)}"
        )
    if enemy_kinds is not None:
        raise ValueError("enemy_kinds is a setting of the quest, not of the archery")
    return GAME


def require_archery(game: str, what: str) -> None:
    """Refuse a config or a model of another game where only the archery is supported.

    Args:
        game: The game of the config or model
        what: What supports only the archery, such as "A curriculum"

    Raises:
        ValueError: Naming both games
    """
    if game != ARCHERY:
        raise ValueError(f"{what} is for game: {ARCHERY} only, not for game: {game}")


def check_config_game(values: object, what: str) -> None:
    """Refuse a config file that names another game than the archery, for a tool whose
    config has no `game`.

    Args:
        values: What the file holds
        what: The tool, such as "The champion gate"

    Raises:
        ValueError: Naming both games
    """
    if isinstance(values, dict):
        require_archery(str(values.get("game", ARCHERY)), what)


__all__ = [
    "ARCHERY",
    "GAME",
    "GAME_NAMES",
    "QUEST",
    "GameName",
    "check_config_game",
    "game_named",
    "require_archery",
]
