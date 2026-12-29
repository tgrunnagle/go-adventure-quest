"""The stepped environment of the quest: a learning enemy against a party of heroes.

Everything that trains or evaluates an enemy builds its environment here, so that all of
it plays the same rooms: the arena, with a party of `PARTY_SIZE` heroes.

Usage:
    from bot.gym.quest_env import quest_env

    env = quest_env(Quest(["brute"]), num_envs=8, http_url=url, seed=0)
"""

from __future__ import annotations

from typing import Any, Literal, get_args

from bot.game.quest import Quest
from bot.game.quest.party import PARTY_SIZE, ScriptedHeroOpponent
from bot.gym.opponents import STATIONARY, Opponent, seed_or_random, stationary_opponent
from bot.gym.stepped_env import SteppedVecEnv

QuestOpponent = Literal["stationary", "scripted_hero"]
"""Who the party of a learning enemy is: heroes that stand still, or scripted ones."""

QUEST_OPPONENTS: tuple[str, ...] = get_args(QuestOpponent)

SCRIPTED_HERO: QuestOpponent = "scripted_hero"

QUEST_MAP: str = "arena"
"""The quest's map for training: one room, with one enemy of each kind that can learn."""


def make_party(stage: str, seed: int | None = None) -> list[Opponent]:
    """The heroes of the party, in the order they join.

    Args:
        stage: One of QUEST_OPPONENTS
        seed: Seed of the scripted heroes' settings (random if None)

    Raises:
        ValueError: If the stage is not one of QUEST_OPPONENTS
    """
    if stage == STATIONARY:
        return [stationary_opponent] * PARTY_SIZE
    if stage == SCRIPTED_HERO:
        seed = seed_or_random(seed)
        return [ScriptedHeroOpponent(seed, seat) for seat in range(PARTY_SIZE)]
    raise ValueError(
        f"Unknown opponent {stage!r} for the quest: choose one of "
        f"{', '.join(QUEST_OPPONENTS)}"
    )


def quest_env(
    game: Quest,
    num_envs: int,
    http_url: str,
    *,
    opponent: str = SCRIPTED_HERO,
    seed: int | None = None,
    **settings: Any,
) -> SteppedVecEnv:
    """The environment of a learning enemy, on the quest's map if none is given.

    Args:
        game: The quest, with the kinds of enemies that learn
        num_envs: Number of rooms stepped together
        http_url: Base URL of the game server's HTTP API
        opponent: Who the party is, one of QUEST_OPPONENTS
        seed: Seed of the rooms, the draws of the learner and the party
        **settings: Further arguments of `SteppedVecEnv`

    Raises:
        ValueError: If the opponent is unknown, or as `SteppedVecEnv`
    """
    first, *others = make_party(opponent, seed)
    if "room_settings" not in settings:
        settings.setdefault("map_type", QUEST_MAP)
    return SteppedVecEnv(
        num_envs,
        http_url,
        seed=seed,
        game=game,
        opponent=first,
        extra_opponents=others,
        **settings,
    )
