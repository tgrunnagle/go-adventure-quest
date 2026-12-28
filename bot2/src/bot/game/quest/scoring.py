"""How an episode of the quest is rewarded and ends, for the enemy that learns.

An episode is won when every hero is dead, whoever killed them, lost when the learner
dies, also in the same step, and drawn at the step limit.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

from bot.adapter import Seats, Stats, StepScore
from bot.game.quest.kinds import HERO
from bot.game.quest.state import QuestState


@dataclass(frozen=True)
class QuestRewardConfig:
    """What the learner is paid.

    Attributes:
        damage_reward: For damage dealt, per full health of a hero
        kill_reward: For each hero killed that the learner has harmed
        death_penalty: For the learner's own death
    """

    damage_reward: float = 1.0
    kill_reward: float = 1.0
    death_penalty: float = -1.0


class QuestMatch:
    """The reward and the end of the episodes of a party's rooms."""

    dead_stay_dead = True

    def __init__(self, reward_config: QuestRewardConfig, max_steps: int) -> None:
        self.reward_config = reward_config
        self.max_steps = max_steps

    def new_scorer(self) -> QuestScorer:
        return QuestScorer(self.reward_config, self.max_steps)


class QuestScorer:
    """Scores one room's episodes from the statistics of its steps."""

    def __init__(self, reward_config: QuestRewardConfig, max_steps: int) -> None:
        self._reward_config = reward_config
        self._max_steps = max_steps
        self._seats = Seats("", ())
        self._kind = ""
        self._steps = 0
        self._damage = self._kills = 0
        self._deaths: dict[str, int] = {}
        self._outcome: str | None = None

    def reset(self, state: QuestState, stats: Stats, seats: Seats) -> None:
        self._seats = seats
        self._kind = state.enemies[seats.agent_id].kind
        self._steps = 0
        self._damage = self._kills = 0
        self._deaths = {}
        self._outcome = None

    def score(self, state: QuestState, stats: Stats) -> StepScore:
        config, seats = self._reward_config, self._seats
        mine = stats[seats.agent_id]
        damage, kills = int(mine["damage"]), int(mine["kills"])
        reward = config.damage_reward * (
            damage - self._damage
        ) / HERO.max_health + config.kill_reward * (kills - self._kills)
        self._damage, self._kills = damage, kills
        deaths = {actor_id: int(entry["deaths"]) for actor_id, entry in stats.items()}
        died = {a for a, count in deaths.items() if count > self._deaths.get(a, 0)}
        self._deaths = deaths
        self._steps += 1

        reason = None
        if deaths[seats.agent_id] > 0:
            reward += config.death_penalty
            self._outcome, reason = "loss", "learner_dead"
        elif all(deaths[hero] > 0 for hero in seats.opponent_ids):
            self._outcome, reason = "win", "heroes_dead"
        terminated = reason is not None
        truncated = not terminated and self._steps >= self._max_steps
        if truncated:
            self._outcome, reason = "draw", "max_timesteps"
        return StepScore(reward, terminated, truncated, reason, frozenset(died))

    def episode_stats(self) -> dict[str, int]:
        return {
            "episode_timesteps": self._steps,
            "episode_kills": self._kills,
            "episode_deaths": self._deaths.get(self._seats.agent_id, 0),
            "episode_damage": self._damage,
        }

    def episode_info(self) -> dict[str, Any]:
        return {
            "kills": self._kills,
            "deaths": self._deaths.get(self._seats.agent_id, 0),
            "damage": self._damage,
            "outcome": self._outcome,
            "kind": self._kind,
        }
