"""The games that the training framework plays, each through its `GameAdapter`.

`bot.game.quest` has the quest, the default of a config that names no game.
`game_named` finds the adapter of the game that a config or a model names.
"""

from collections.abc import Callable, Sequence
from typing import TypeAlias

from bot.adapter import GameAdapter
from bot.game.quest import Quest

GameName: TypeAlias = str
"""A game of `GAMES`, as a config and a model's metadata name it."""

QUEST: GameName = "quest"

DEFAULT_GAME: GameName = QUEST
"""The game of a config that names none."""

REMOVED_GAME: GameName = "archery"
"""A game that is no longer here. A model whose metadata names no game is of it, since
it was the only one when such metadata was written."""

GAMES: dict[GameName, Callable[[], GameAdapter]] = {QUEST: Quest}
"""The games that models are trained for, by name. A test can add one of its own."""


def check_game(name: object) -> str:
    """The name of a game, if it is one of `GAMES`.

    Raises:
        ValueError: If it is not, naming the game
    """
    if name == REMOVED_GAME:
        raise ValueError(
            f"game: {REMOVED_GAME} has been removed, with its models: choose one of "
            f"{', '.join(GAMES)}"
        )
    if not isinstance(name, str) or name not in GAMES:
        raise ValueError(f"Unknown game {name!r}: choose one of {', '.join(GAMES)}")
    return name


def game_named(name: str, enemy_kinds: Sequence[str] | None = None) -> GameAdapter:
    """The adapter of a game.

    Args:
        name: One of `GAMES`
        enemy_kinds: The kinds of enemies that learn in the quest, every one that can
            if None

    Raises:
        ValueError: If the game is unknown, or enemy_kinds is empty, names an unknown
            kind or is given for another game
    """
    check_game(name)
    if name == QUEST:
        return Quest(enemy_kinds)
    if enemy_kinds is not None:
        raise ValueError(f"enemy_kinds is a setting of game: {QUEST}, not {name}")
    return GAMES[name]()


__all__ = [
    "DEFAULT_GAME",
    "GAMES",
    "QUEST",
    "REMOVED_GAME",
    "GameName",
    "check_game",
    "game_named",
]
