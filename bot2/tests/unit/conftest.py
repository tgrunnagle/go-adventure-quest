"""Fixtures of every unit test."""

import pytest

from bot.game import GAMES
from tests.unit.toy_game import TOY, ToyGame


@pytest.fixture(autouse=True)
def toy_game(monkeypatch: pytest.MonkeyPatch) -> None:
    """Make configs, models and the registry know the toy game."""
    monkeypatch.setitem(GAMES, TOY, ToyGame)
