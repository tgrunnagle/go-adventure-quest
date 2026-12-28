"""Registry models as the opponent in the stepped environment.

A `ModelOpponent` plays the opponent player with frozen policies. Each env's
episode has one model, chosen when the episode starts, or the rule-based bot.

A model decides at its own interval, its `decision_ticks`: for an env whose
sim time since its episode began is a multiple of 20 x decision_ticks ms. On
those steps the opponent builds the opponent player's observation for each env
a model decides in, runs one forward pass per distinct model, samples controls,
and turns them into events with the control mapping, as the environment does for
the agent. On the other steps it sends nothing for that env, as a live bot sends
nothing between decisions. The rule-based bot decides every step.

Usage:
    from bot.gym.model_opponent import ModelOpponent

    opponent = ModelOpponent(
        load_policy,
        lambda env_index, episode: "ppo_gen_000",
        decision_ticks=lambda model_id: 4,
    )
    env = SteppedVecEnv(num_envs=8, http_url=url, opponent=opponent)
"""

from __future__ import annotations

from collections.abc import Callable, Sequence
from dataclasses import dataclass

import numpy as np

from bot.adapter import Controls, Event, GameAdapter, State
from bot.bots.neural_net_bot import ControlsModel
from bot.game import GAME
from bot.gym.opponents import STATIONARY, RuleBasedOpponent
from bot.models import TICK_MS

ModelChooser = Callable[[int, int], str | None]
"""The model for an env's episode, from the env index and the episode number:
a model ID, `stationary` (`STATIONARY`) for a player that sends no events, or None
for the rule-based bot."""

DecisionTicks = Callable[[str], int]
"""A model's decision interval in 20 ms ticks, from its ID."""


@dataclass
class _Episode:
    """One env's current episode, from the opponent's side."""

    number: int
    model_id: str | None
    # What the control mapping starts from, and what the model chose.
    in_effect: Controls
    chosen: Controls
    # The room's sim time at the episode's first step, once it is seen.
    start_ms: int | None = None


class ModelOpponent:
    """Frozen policies as the opponent, one model per env's episode.

    An env's first reset starts its episode 0, as in `SteppedVecEnv`.
    """

    def __init__(
        self,
        load_policy: Callable[[str], ControlsModel],
        choose_model: ModelChooser,
        rule_based: RuleBasedOpponent | None = None,
        decision_ticks: DecisionTicks | None = None,
        game: GameAdapter = GAME,
    ) -> None:
        """Initialize the opponent.

        Args:
            load_policy: The policy of a model ID. It is called for every
                forward pass, so it should keep what it has loaded
            choose_model: Chooses the model of each episode as it starts
            rule_based: Plays the episodes without a model (the reference
                bot if None)
            decision_ticks: Each model's decision interval in 20 ms ticks,
                such as `FrozenPolicies.decision_ticks`; it should be a
                multiple of the rooms' ticks per step. If None, every model
                decides every step
            game: The game the models play
        """
        self._load_policy = load_policy
        self._choose_model = choose_model
        self._rule_based = rule_based or RuleBasedOpponent()
        self._decision_ticks = decision_ticks
        self._game = game
        self._observer = game.new_observer()
        self._episodes: dict[int, _Episode] = {}

    def __call__(
        self,
        states: Sequence[State],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[Event]]:
        self.reset([i for i in range(len(states)) if i not in self._episodes])
        events: list[list[Event]] = [[] for _ in states]
        envs_by_model: dict[str, list[int]] = {}
        for i, state in enumerate(states):
            episode = self._episodes[i]
            if episode.start_ms is None:
                episode.start_ms = sim_times_ms[i]
            model_id = episode.model_id
            if model_id is None:
                events[i] = self._rule_based.decide(
                    i, state, player_ids[i], sim_times_ms[i]
                )
            elif model_id == STATIONARY:
                continue
            elif self._decides(model_id, sim_times_ms[i] - episode.start_ms):
                envs_by_model.setdefault(model_id, []).append(i)

        for model_id, envs in envs_by_model.items():
            observations = np.stack(
                [
                    self._observer.build(
                        states[i],
                        player_ids[i],
                        now_ms=float(sim_times_ms[i]),
                        previous_controls=self._episodes[i].chosen,
                    )
                    for i in envs
                ]
            )
            actions, _ = self._load_policy(model_id).predict(
                observations, deterministic=False
            )
            for i, action in zip(envs, actions, strict=True):
                events[i] = self._map(
                    i, action, states[i], player_ids[i], sim_times_ms[i]
                )
        return events

    def _decides(self, model_id: str, episode_ms: int) -> bool:
        """Whether a model decides this far into an episode."""
        if self._decision_ticks is None:
            return True
        return episode_ms % (TICK_MS * self._decision_ticks(model_id)) == 0

    def _map(
        self,
        env_index: int,
        action: np.ndarray,
        state: State,
        player_id: str,
        sim_time_ms: int,
    ) -> list[Event]:
        """The events for one env's sampled controls, which it remembers."""
        episode = self._episodes[env_index]
        wanted = self._game.controls_from_action(action.tolist())
        events = self._game.map_controls(
            episode.in_effect, wanted, state, player_id, sim_time_ms
        )
        episode.in_effect = self._game.controls_in_effect(wanted, state, player_id)
        episode.chosen = wanted
        return events

    def reset(self, env_indices: Sequence[int]) -> None:
        """Start the next episode of the given envs, choosing its model."""
        self._rule_based.reset(env_indices)
        for i in env_indices:
            previous = self._episodes.get(i)
            number = 0 if previous is None else previous.number + 1
            nothing = self._game.no_controls()
            self._episodes[i] = _Episode(
                number, self._choose_model(i, number), nothing, nothing
            )

    def on_deaths(self, env_indices: Sequence[int]) -> None:
        """Count jump, dive and dash as released for the players that died, so a
        model that still holds them at its next decision presses them again.

        The rule-based bot needs no telling: it lets go of each jump and dash on the
        next step, and presses a move key again when it is not moving.
        """
        for i in env_indices:
            episode = self._episodes[i]
            episode.in_effect = self._game.controls_after_death(episode.in_effect)

    def model_id(self, env_index: int) -> str | None:
        """The model playing an env's current episode (None: the rule-based bot;
        `stationary`: nobody)."""
        return self._episodes[env_index].model_id
