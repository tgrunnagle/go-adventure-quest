"""Integration tests for a learning enemy of the quest, against a real server.

The server must run with TRAINING_STEP_API_ENABLED=true (`task compose` sets it).
Stepped rooms are deterministic for a seed, so each test plays the same episodes every
time. Criteria are those of issue #22.
"""

import math
from collections import Counter
from collections.abc import Generator, Mapping, Sequence
from contextlib import contextmanager
from pathlib import Path
from typing import Any

import numpy as np
import pytest

from bot.adapter import StepScore
from bot.game.quest import Quest
from bot.game.quest.controls import (
    NUM_LOOK_DIRECTIONS,
    QuestControls,
    control_events,
    key_event,
    look_event,
    walk_towards,
)
from bot.game.quest.kinds import ENEMY_KINDS
from bot.game.quest.scoring import QuestMatch, QuestScorer
from bot.game.quest.state import QuestState
from bot.gym.quest_env import quest_env
from bot.gym.stepped_env import SteppedVecEnv
from bot.models import TICK_MS
from bot.training.registry import ModelRegistry
from tests.conftest import requires_server
from tests.integration.test_quest_training import ROLLOUT, _bot, _config

DECISION: dict[str, int] = {"ticks_per_step": 4, "decision_steps": 2}
"""The decision interval of config/quest.yaml: 160 ms."""

KINDS = tuple(ENEMY_KINDS)


@contextmanager
def _env(url: str, game: Quest, **settings: Any) -> Generator[SteppedVecEnv]:
    values: dict[str, Any] = {"num_envs": 1, "seed": 0} | settings
    env = quest_env(game, http_url=url, **values)
    try:
        yield env
    finally:
        env.close()


def _actions(*controls: QuestControls) -> np.ndarray:
    return np.array([[c.walk, c.look, c.attack] for c in controls], dtype=np.int64)


def _random_actions(rng: np.random.Generator, num_envs: int) -> np.ndarray:
    return rng.integers([0, 0, 0], Quest.action_dims, size=(num_envs, 3))


def _state(env: SteppedVecEnv, index: int = 0) -> QuestState:
    return env._state(env._rooms[index])


def _play(env: SteppedVecEnv, episodes: int, seed: int = 0) -> list[dict[str, Any]]:
    """The infos of the first episodes to end, with random actions."""
    rng = np.random.default_rng(seed)
    env.reset()
    ended: list[dict[str, Any]] = []
    while len(ended) < episodes:
        _, _, dones, infos = env.step(_random_actions(rng, env.num_envs))
        ended += [
            info["episode"] for info, done in zip(infos, dones, strict=True) if done
        ]
    return ended[:episodes]


@pytest.mark.integration
class TestQuestEnv:
    @requires_server
    @pytest.mark.parametrize("kind", KINDS)
    def test_engaged_enemy_follows_the_training_step(
        self, server_url: str, kind: str
    ) -> None:
        """AC1.1: it walks right at its speed, away from the heroes at its left, whom
        its script would attack."""
        step_px = ENEMY_KINDS[kind].speed_px_per_sec * 0.16
        with _env(server_url, Quest([kind]), opponent="stationary", **DECISION) as env:
            env.reset()
            learner = env.agent_id(0)
            away = _actions(QuestControls(walk=1, look=0))
            for _ in range(100):
                if _state(env).actor(learner).engaged:
                    break
                env.step(_actions(QuestControls()))
            before = _state(env).actor(learner)
            assert before.engaged
            assert all(h.x < before.x for h in _state(env).heroes.values())
            # The script may have begun an attack, which goes on until it is over
            while before.swing:
                env.step(away)
                before = _state(env).actor(learner)
            for _ in range(4):
                env.step(away)
                after = _state(env).actor(learner)
                assert (after.x - before.x, after.y) == (
                    pytest.approx(step_px),
                    pytest.approx(before.y),
                )
                assert (after.direction, after.swing) == (0, "")
                before = after

    @requires_server
    def test_enemy_left_alone_follows_its_script(self, server_url: str) -> None:
        """The other two enemies of the room, and the learner's own script, go to the
        heroes: what the test above says they would do."""
        with _env(server_url, _ScriptedQuest(), opponent="stationary") as env:
            env.reset()
            start = _state(env)
            for _ in range(15):
                env.step(_actions(QuestControls()))
            end = _state(env)
            assert any(end.enemies[i].x < start.enemies[i].x - 20 for i in end.enemies)

    @requires_server
    def test_episode_ends_as_win_loss_and_draw(self, server_url: str) -> None:
        """AC2.1: a party that stands still dies, a skeleton that stands still is
        killed by a scripted party, and the step limit ends the rest."""
        stand = _actions(QuestControls())
        stages = [
            ("win", "heroes_dead", "stationary", 750),
            ("loss", "learner_dead", "scripted_hero", 750),
            ("draw", "max_timesteps", "stationary", 10),
        ]
        for outcome, reason, opponent, limit in stages:
            with _env(
                server_url,
                Quest(["skeleton"]),
                opponent=opponent,
                max_episode_steps=limit,
                **DECISION,
            ) as env:
                env.reset()
                learner = env.agent_id(0)
                for decision in range(1, limit + 1):
                    before = _state(env)
                    _, rewards, dones, infos = env.step(stand)
                    if dones[0]:
                        break
                    assert not before.actor(learner).dead
                assert dones[0], f"no {outcome}"
                assert infos[0]["termination_reason"] == reason
                episode = infos[0]["episode"]
                assert (episode["outcome"], episode["kind"]) == (outcome, "skeleton")
                assert episode["deaths"] == (outcome == "loss")
                assert infos[0]["TimeLimit.truncated"] == (outcome == "draw")
                if outcome == "draw":
                    assert decision == limit // DECISION["decision_steps"]
                if outcome == "loss":
                    assert rewards[0] < 0
                # The next episode begins with everybody alive
                state = _state(env)
                actors = [*state.heroes.values(), *state.enemies.values()]
                assert all(not a.dead and a.health == a.max_health for a in actors)

    @requires_server
    def test_same_seed_and_actions_give_the_same_episodes(
        self, server_url: str
    ) -> None:
        """AC2.2: observations, rewards and ends, over several episodes per room."""

        def play(seed: int) -> list[Any]:
            rng = np.random.default_rng(5)
            with _env(server_url, Quest(), num_envs=4, seed=seed, **DECISION) as env:
                played: list[Any] = [np.asarray(env.reset())]
                for _ in range(300):
                    observations, rewards, dones, infos = env.step(
                        _random_actions(rng, 4)
                    )
                    played += [np.asarray(observations), rewards, dones]
                    played += [
                        np.array([info["episode"]["r"], info["episode"]["l"]])
                        for info in infos
                        if "episode" in info
                    ]
            return played

        first, second, other = play(3), play(3), play(4)
        assert sum(int(d.sum()) for d in first if d.dtype == bool) >= 8
        assert len(first) == len(second)
        for a, b in zip(first, second, strict=True):
            np.testing.assert_array_equal(a, b)
        assert any(
            a.shape != b.shape or (a != b).any()
            for a, b in zip(first, other, strict=False)
        )

    @requires_server
    @pytest.mark.parametrize("kinds", [KINDS, ("skeleton", "brute"), ("archer",)])
    def test_learners_are_of_the_configs_kinds(
        self, server_url: str, kinds: tuple[str, ...]
    ) -> None:
        """AC2.2: over 60 episodes each kind learns in some, and no other does."""
        with _env(server_url, Quest(kinds), num_envs=6, **DECISION) as env:
            learned = Counter(episode["kind"] for episode in _play(env, 60))
        assert set(learned) == set(kinds)

    @requires_server
    def test_party_wins_some_and_loses_some(self, server_url: str) -> None:
        """AC2.3: 40 episodes against the three enemies as their script plays them."""
        with _env(
            server_url,
            _ScriptedQuest(),
            num_envs=8,
            max_episode_steps=1500,
            **DECISION,
        ) as env:
            ended = Counter(episode["outcome"] for episode in _play(env, 40))
        assert ended["win"] > 0 and ended["loss"] > 0
        assert ended["draw"] == 0

    @requires_server
    def test_learner_is_engaged_in_most_decisions(self, server_url: str) -> None:
        """AC2.4: what a policy decides reaches the game, over 60 episodes."""
        rng = np.random.default_rng(0)
        engaged = decisions = episodes = 0
        with _env(server_url, Quest(), num_envs=6, **DECISION) as env:
            env.reset()
            while episodes < 60:
                for index in range(6):
                    learner = env.agent_id(index)
                    engaged += _state(env, index).actor(learner).engaged
                    decisions += 1
                _, _, dones, _ = env.step(_random_actions(rng, 6))
                episodes += int(dones.sum())
        assert engaged > decisions / 2

    @requires_server
    def test_observations_stay_in_range(self, server_url: str) -> None:
        rng = np.random.default_rng(1)
        with _env(server_url, Quest(), num_envs=4, **DECISION) as env:
            observations = env.reset()
            for _ in range(200):
                assert all(
                    env.observation_space.contains(o) for o in np.asarray(observations)
                )
                observations, *_ = env.step(_random_actions(rng, 4))

    @requires_server
    def test_map_larger_than_the_screen(self, server_url: str) -> None:
        """Nobody stands in a wall beyond the first screen, and the map ends there."""
        with _env(server_url, Quest(), map_type="vale") as env:
            env.reset()
            state = _state(env)
            actors = [*state.heroes.values(), *state.enemies.values()]
            assert max(actor.x for actor in actors) > 800
            for actor in actors:
                here = (np.array([actor.x]), np.array([actor.y]))
                assert not state.walls.solid(*here).any(), actor
            # The Vale is 2000 px wide and 1500 px high
            past_the_edge = (np.array([2001.0, 1000.0]), np.array([750.0, 1501.0]))
            assert state.walls.solid(*past_the_edge).all()

    @requires_server
    def test_model_plays_in_a_room_with_items(
        self, tmp_path: Path, server_url: str
    ) -> None:
        """AC1.6 of issue #26: a trained model controls an enemy of an arena in which a
        hero shoots with a bow. Items and the bolts of heroes change nothing in what it
        observes. No model is shipped yet, so the test trains one in a short run."""
        config = _config(
            tmp_path / "quest.yaml",
            total_timesteps=ROLLOUT,
            enemy_kinds=list(KINDS),
            eval_episodes=1,
        )
        start = ("train", "start", "--config", str(config), "--server", server_url)
        _bot(tmp_path, *start)
        registry = ModelRegistry(tmp_path / "model_registry")
        [metadata] = registry.list_models()
        model, _ = registry.get_sb3_model(metadata.model_id, device="cpu")

        game = _WatchedQuest()
        seen: Counter[str] = Counter()
        with _env(server_url, game, opponent="stationary", **DECISION) as env:
            env.opponents[0] = _BowHero(game)
            observations = np.asarray(env.reset())
            for _ in range(120):
                learner = env.agent_id(0)
                without = {
                    object_id: state
                    for object_id, state in game.objects.items()
                    if state["objectType"] != "item"
                    and not (state["objectType"] == "bolt" and state["fac"] == "heroes")
                }
                state = _state(env)
                bare = game.parse_state(without, [*state.heroes], state, (800, 600))
                np.testing.assert_array_equal(
                    observations[0], game.new_observer().build(bare, learner, 0.0)
                )
                left_out = [
                    state["objectType"]
                    for object_id, state in game.objects.items()
                    if object_id not in without
                ]
                seen.update(set(left_out))

                before = state.actor(learner)
                actions, _ = model.predict(observations, deterministic=False)
                # It walks and looks as the model says. In an attack it would not turn
                actions[0][2] = 0
                observations, _, dones, _ = env.step(actions)
                observations = np.asarray(observations)
                if dones[0]:
                    break
                after = _state(env).actor(learner)
                # Without a target, or in an attack of its script, inputs do not turn it
                if before.engaged and after.engaged and not before.swing:
                    seen["controlled"] += 1
                    look = actions[0][1] * 2 * math.pi / NUM_LOOK_DIRECTIONS
                    assert math.cos(after.direction - look) == pytest.approx(1)
        assert seen["item"] > 10 and seen["bolt"] > 3, seen
        assert seen["controlled"] > 0, seen

    def test_the_decision_interval_is_that_of_the_step(self) -> None:
        """The distances above are for 160 ms."""
        assert math.prod(DECISION.values()) * TICK_MS == 160


class _WatchedQuest(Quest):
    """The quest, with the states of the last step as the server sent them."""

    objects: Mapping[str, Any] = {}

    def parse_state(
        self, objects: Mapping[str, Any], *args: Any, **kwargs: Any
    ) -> QuestState:
        if any(state["objectType"] == "item" for state in objects.values()):
            self.objects = objects
        return super().parse_state(objects, *args, **kwargs)


class _BowHero:
    """A hero that goes to the bow of the arena, takes and equips it, and then shoots at
    the nearest living enemy."""

    def __init__(self, game: _WatchedQuest) -> None:
        self._game = game

    def __call__(
        self,
        states: Sequence[QuestState],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[dict[str, Any]]]:
        [state], [hero_id] = states, player_ids
        me = state.heroes[hero_id]
        objects = self._game.objects
        [(bow_id, bow)] = [(i, o) for i, o in objects.items() if o.get("kind") == "bow"]
        if objects[hero_id]["eq"] == bow_id:
            enemies = [e for e in state.enemies.values() if not e.dead]
            target = min(enemies, key=me.distance_to)
            aim = math.atan2(target.y - me.y, target.x - me.x)
            stand = control_events(QuestControls())
            return [[*stand, look_event(aim), key_event("SPACE", True)]]
        if bow["own"] == hero_id:
            return [[{"type": "equip", "target": bow_id}]]
        walk = QuestControls(walk=walk_towards(bow["x"] - me.x, bow["y"] - me.y))
        return [[*control_events(walk), {"type": "pickup"}]]

    def reset(self, env_indices: Sequence[int]) -> None:
        pass


class _BattleScorer(QuestScorer):
    """Ends an episode when a whole side is dead, not when the learner is: a win for
    the enemies or a loss."""

    def score(self, state: QuestState, stats: Any) -> StepScore:
        score = super().score(state, stats)
        heroes = all(hero.dead for hero in state.heroes.values())
        enemies = all(enemy.dead for enemy in state.enemies.values())
        self._outcome = "win" if heroes else "loss" if enemies else "draw"
        ended = heroes or enemies
        return StepScore(
            score.reward,
            ended,
            not ended and self._steps >= self._max_steps,
            "side_dead" if ended else None,
            score.died,
        )


class _BattleMatch(QuestMatch):
    def new_scorer(self) -> QuestScorer:
        return _BattleScorer(self.reward_config, self.max_steps)


class _ScriptedQuest(Quest):
    """The quest with nobody learning: every enemy follows the server's script."""

    def new_match(self, *args: Any, **kwargs: Any) -> QuestMatch:
        match = super().new_match(*args, **kwargs)
        return _BattleMatch(match.reward_config, match.max_steps)

    def map_controls(
        self,
        previous: QuestControls,
        wanted: QuestControls,
        state: QuestState,
        player_id: str,
        now_ms: float,
    ) -> list[dict[str, Any]]:
        return []
