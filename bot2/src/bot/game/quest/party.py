"""The scripted heroes of the party that a learning enemy fights. They exist for
training and evaluation only.

A `ScriptedHero` walks to the nearest enemy, strikes when it is in reach, and steps aside
from a wind-up that would hit it. How well it does that is drawn for each episode
(`HeroSettings`), so that the learner cannot learn one hero's habits.
"""

from __future__ import annotations

import math
from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any

import numpy as np

from bot.game.quest.controls import (
    MOVE_KEYS,
    WALK_KEYS,
    key_event,
    look_event,
    walk_towards,
)
from bot.game.quest.kinds import ENEMY_KINDS, HERO
from bot.game.quest.state import ActorState, QuestState

PARTY_SIZE: int = 2
"""Heroes in a party."""

# Ranges that each episode's settings are drawn from.
DODGE_SHARE = (0.2, 0.9)
REACTION_MS = (80.0, 320.0)
STRIKE_ROOM_PX = (2.0, 14.0)

SAFE_PX: float = 12.0
"""How much further than an attack reaches a hero goes when it steps aside."""

LOOK_AHEAD_PX: float = 30.0
"""How far a hero looks for a wall in its way."""

KEEP_TARGET_PX: float = 40.0
"""How much nearer another enemy has to be for a hero to turn to it."""


@dataclass(frozen=True)
class HeroSettings:
    """How a hero plays for an episode.

    Attributes:
        dodge_share: Share of the wind-ups it steps aside from
        reaction_ms: Sim time before it reacts to one
        strike_room_px: How much nearer than its reach it goes before it strikes
    """

    dodge_share: float
    reaction_ms: float
    strike_room_px: float

    @classmethod
    def draw(cls, rng: np.random.Generator) -> HeroSettings:
        return cls(
            rng.uniform(*DODGE_SHARE),
            rng.uniform(*REACTION_MS),
            rng.uniform(*STRIKE_ROOM_PX),
        )


class ScriptedHero:
    """Plays one hero for one episode."""

    def __init__(self, hero_id: str, rng: np.random.Generator) -> None:
        self.hero_id = hero_id
        self.settings = HeroSettings.draw(rng)
        self._rng = rng
        self._held = ""
        # Whether its last decision was a strike
        self._struck = False
        self._target: str | None = None
        # The side it walks around a wall on, while one is in its way
        self._side = 0
        # When each wind-up that goes on was first seen, and whether it dodges it
        self._wind_ups: dict[str, tuple[float, bool]] = {}

    def decide(self, state: QuestState, now_ms: float) -> list[dict[str, Any]]:
        """The hero's inputs for a step, as actions of the training step API."""
        me = state.heroes[self.hero_id]
        struck, self._struck = self._struck, False
        self._watch(state, now_ms)
        if me.dead or me.swing:
            return []
        aside = self._step_aside(me, state, now_ms)
        if aside is not None:
            return self._walk(self._free_way(me, state, *aside))
        target = self._choose_target(me, state)
        if target is None:
            return self._walk(0)
        reach = HERO.attack.reach_px + me.radius + target.radius
        if me.distance_to(target) <= reach - self.settings.strike_room_px and (
            state.walls.is_free(me.x, me.y, target.x, target.y)
        ):
            direction = math.atan2(target.y - me.y, target.x - me.x)
            # A blow stops it by itself. If the last one did not begin, for want of
            # stamina, it lets go of its keys so as not to walk on into its target
            stand = self._walk(0) if struck else []
            self._struck = True
            return [*stand, look_event(direction), key_event("SPACE", True)]
        return self._walk(self._way_to(me, state, target))

    def _watch(self, state: QuestState, now_ms: float) -> None:
        """Note which enemies wind up, and choose once for each whether to dodge."""
        seen: dict[str, tuple[float, bool]] = {}
        for enemy_id, enemy in state.enemies.items():
            if enemy.swing in ("windup", "strike"):
                seen[enemy_id] = self._wind_ups.get(enemy_id) or (
                    now_ms,
                    self._rng.random() < self.settings.dodge_share,
                )
        self._wind_ups = seen

    def _choose_target(self, me: ActorState, state: QuestState) -> ActorState | None:
        """The nearest living enemy, or the one it goes for already if that is about as
        near."""
        living = [enemy for enemy in state.enemies.values() if not enemy.dead]
        if not living:
            return None
        target = min(
            living,
            key=lambda e: (
                me.distance_to(e) - KEEP_TARGET_PX * (e.actor_id == self._target)
            ),
        )
        self._target = target.actor_id
        return target

    def _step_aside(
        self, me: ActorState, state: QuestState, now_ms: float
    ) -> tuple[float, float] | None:
        """Where to go to get out of the way of an enemy that winds up or strikes, or
        None. A bolt in flight is not dodged."""
        for enemy_id, (since, dodges) in self._wind_ups.items():
            if not dodges or now_ms - since < self.settings.reaction_ms:
                continue
            enemy = state.enemies[enemy_id]
            attack = ENEMY_KINDS[enemy.kind].attack_with(enemy.attack)
            if attack.mechanic == "sweep":
                reach = enemy.radius + attack.reach_px + me.radius + SAFE_PX
                if me.distance_to(enemy) < reach:
                    return me.x - enemy.x, me.y - enemy.y
                continue
            if attack.mechanic == "shot":
                width, length = attack.bolt_radius_px, attack.bolt_range_px
            else:
                width = enemy.radius
                charge = attack.charge_speed_px_per_sec * attack.charge_ms / 1000
                length = charge + enemy.radius
            aside = _out_of_line(me, enemy.x, enemy.y, enemy.direction, width, length)
            if aside is not None:
                return aside
        return None

    def _way_to(self, me: ActorState, state: QuestState, target: ActorState) -> int:
        """The choice of walking that leads to a target, around a wall in the way."""
        x, y = target.x - me.x, target.y - me.y
        if state.walls.is_free(me.x, me.y, target.x, target.y, me.radius - 1):
            self._side = 0
            return walk_towards(x, y)
        if self._side == 0:
            self._side = 1 if self._rng.random() < 0.5 else -1
        return self._free_way(me, state, x, y)

    def _free_way(self, me: ActorState, state: QuestState, x: float, y: float) -> int:
        """The choice of walking nearest to a direction that no wall is in the way of,
        looked for on the side that the hero keeps to."""
        wanted = walk_towards(x, y)
        if wanted == 0:
            return 0
        side = self._side or 1
        for turn in (0, side, 2 * side, 3 * side, -side, -2 * side, -3 * side, 4):
            walk = (wanted - 1 + turn) % 8 + 1
            angle = (walk - 1) * math.pi / 4
            if state.walls.is_free(
                me.x,
                me.y,
                me.x + LOOK_AHEAD_PX * math.cos(angle),
                me.y + LOOK_AHEAD_PX * math.sin(angle),
                me.radius - 1,
            ):
                return walk
        return wanted

    def _walk(self, walk: int) -> list[dict[str, Any]]:
        """The key events that change what is held to a choice of walking."""
        held, self._held = self._held, WALK_KEYS[walk]
        return [
            key_event(key, key in self._held)
            for key in MOVE_KEYS
            if (key in held) != (key in self._held)
        ]


def _out_of_line(
    me: ActorState,
    x: float,
    y: float,
    direction: float,
    width: float,
    length: float,
) -> tuple[float, float] | None:
    """The way to the side out of the path of something that goes straight on from a
    place, or None if a hero is not in it."""
    along_x, along_y = math.cos(direction), math.sin(direction)
    off_x, off_y = me.x - x, me.y - y
    ahead = off_x * along_x + off_y * along_y
    aside = off_y * along_x - off_x * along_y
    if not 0 <= ahead <= length + me.radius:
        return None
    if abs(aside) > width + me.radius + SAFE_PX:
        return None
    side = 1.0 if aside >= 0 else -1.0
    return -along_y * side, along_x * side


class ScriptedHeroOpponent:
    """One seat of the party, played by a `ScriptedHero` per env (an `Opponent`).

    An episode's hero draws from a generator seeded with the seed, the seat, the env
    index and the episode number, so it does not depend on the other envs. An env's
    first reset starts its episode 0, as in `SteppedVecEnv`.
    """

    def __init__(self, seed: int, seat: int) -> None:
        self.seed = seed
        self.seat = seat
        self._heroes: dict[int, ScriptedHero] = {}
        self._episodes: dict[int, int] = {}

    def __call__(
        self,
        states: Sequence[QuestState],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[dict[str, Any]]]:
        return [
            self._hero(i, hero_id).decide(state, now_ms)
            for i, (state, hero_id, now_ms) in enumerate(
                zip(states, player_ids, sim_times_ms, strict=True)
            )
        ]

    def reset(self, env_indices: Sequence[int]) -> None:
        for i in env_indices:
            self._heroes.pop(i, None)
            self._episodes[i] = self._episodes.get(i, -1) + 1

    def _hero(self, env_index: int, hero_id: str) -> ScriptedHero:
        hero = self._heroes.get(env_index)
        if hero is None:
            rng = np.random.default_rng(
                [self.seed, self.seat, env_index, self._episodes.get(env_index, 0)]
            )
            hero = self._heroes[env_index] = ScriptedHero(hero_id, rng)
        return hero
