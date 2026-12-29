"""The games: everything about them that the training framework is not.

The modules here are the archery's, and `bot.game.quest` has the quest's. The framework
plays a game through its `GameAdapter`: `GAME` is the archery's, which is the default
everywhere, and `game_named` finds the one of a config or a model.
"""

from collections.abc import Callable, Sequence
from typing import TypeAlias

from bot.adapter import GameAdapter
from bot.game.archery import Archery
from bot.game.quest import Quest

GameName: TypeAlias = str
"""A game of `GAMES`, as a config and a model's metadata name it."""

ARCHERY: GameName = "archery"
QUEST: GameName = "quest"

GAME: GameAdapter = Archery()
"""The archery, the game of everything that names none."""

GAMES: dict[GameName, Callable[[], GameAdapter]] = {
    ARCHERY: lambda: GAME,
    QUEST: Quest,
}
"""The games that models are trained for, by name. A test can add one of its own."""


def check_game(name: object) -> str:
    """The name of a game, if it is one of `GAMES`.

    Raises:
        ValueError: If it is not
    """
    if not isinstance(name, str) or name not in GAMES:
        raise ValueError(f"Unknown game {name!r}: choose one of {', '.join(GAMES)}")
    return name


def game_named(name: str, enemy_kinds: Sequence[str] | None = None) -> GameAdapter:
    """The adapter of a game.

    Args:
        name: One of `GAMES`
        enemy_kinds: The kinds of enemies that learn in the quest, every kind if None

    Raises:
        ValueError: If the game is unknown, or enemy_kinds is empty, names an unknown
            kind or is given for another game
    """
    if name == QUEST:
        return Quest(enemy_kinds)
    check_game(name)
    if enemy_kinds is not None:
        raise ValueError(f"enemy_kinds is a setting of game: {QUEST}, not {name}")
    return GAMES[name]()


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
    "GAMES",
    "QUEST",
    "GameName",
    "check_config_game",
    "check_game",
    "game_named",
    "require_archery",
]
