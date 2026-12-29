"""AC2.5 of #27: what the help of `bot` and of each of its commands names."""

import re
from typing import Any

import pytest
import typer
from typer.testing import CliRunner

from bot.cli.main import app

REMOVED = re.compile(
    r"archery|\barrow|stomp|rule.based|champion|recipe|lineup|slots|\bbalance\b|hiding"
    r"|imitation|teammate|\bteams?\b|model gate|mechanics\.yaml|pipeline\.yaml"
    r"|config/(training|curriculum|network_base)\.yaml",
    re.IGNORECASE,
)
"""The commands, options, opponents and files that went with the archery."""


def _commands(command: Any, path: tuple[str, ...] = ()) -> list[tuple]:
    """The path of a command, and of every command below it."""
    below: dict = getattr(command, "commands", {})
    return [path] + [
        found for name, sub in below.items() for found in _commands(sub, (*path, name))
    ]


COMMANDS = _commands(typer.main.get_command(app))


def test_model_commands() -> None:
    """The tools for a champion of the archery are gone, and the others stay."""
    names = {path[1] for path in COMMANDS if len(path) == 2 and path[0] == "model"}
    assert names == {
        *("list", "show", "compare", "evaluate", "export", "copy", "delete"),
    }


@pytest.mark.parametrize("path", COMMANDS, ids=lambda path: " ".join(path) or "bot")
def test_help_names_nothing_removed(path: tuple[str, ...]) -> None:
    result = CliRunner().invoke(app, [*path, "--help"], env={"COLUMNS": "200"})
    assert result.exit_code == 0, result.output
    # The colours that CI forces would split the names
    text = re.sub(r"\x1b\[[0-9;]*m", "", result.output)
    assert "Usage:" in text
    assert [found.group() for found in REMOVED.finditer(text)] == []


@pytest.mark.parametrize("command", ["gate", "balance", "hiding-test"])
def test_removed_command_is_unknown(command: str) -> None:
    result = CliRunner().invoke(app, ["model", command, "ppo_gen_000"])
    assert result.exit_code == 2
    assert "No such command" in result.output
