"""Fixtures for the CLI tests."""

import os
from collections.abc import Iterator
from pathlib import Path

import pytest
import torch

BOT2_DIR = Path(__file__).parents[3]

KNOW_THE_TOY_GAME = """
from bot.game import GAMES
from tests.unit.toy_game import ToyGame

GAMES[ToyGame.name] = ToyGame
"""


@pytest.fixture(autouse=True)
def _keep_torch_threads() -> Iterator[None]:
    """Undo the one-thread limit a CLI training run sets on the whole process."""
    threads = torch.get_num_threads()
    yield
    torch.set_num_threads(threads)


@pytest.fixture
def toy_game_in_children(
    tmp_path_factory: pytest.TempPathFactory, monkeypatch: pytest.MonkeyPatch
) -> None:
    """Python processes that the test starts know the toy game too: Python imports
    `sitecustomize` as it starts."""
    directory = tmp_path_factory.mktemp("site")
    (directory / "sitecustomize.py").write_text(KNOW_THE_TOY_GAME)
    monkeypatch.setenv("PYTHONPATH", os.pathsep.join([str(directory), str(BOT2_DIR)]))
