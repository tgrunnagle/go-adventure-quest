"""The archery: everything about the game that the training framework is not.

`GAME` is its `GameAdapter`, through which the framework plays it.
"""

from bot.adapter import GameAdapter
from bot.game.archery import Archery

GAME: GameAdapter = Archery()
"""The game that this repository trains for."""

__all__ = ["GAME"]
