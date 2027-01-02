"""The quest's side of the training framework: a learning enemy against a party.

Criteria are those of issue #22.
"""

import asyncio
import dataclasses
import json
import math
from pathlib import Path
from typing import Any

import numpy as np
import pytest

from bot.adapter import DrawsLearner, Seats
from bot.config import PPOConfig, PPOCoreConfig
from bot.game.quest import Quest
from bot.game.quest.controls import QuestControls, control_events, walk_towards
from bot.game.quest.kinds import (
    ENEMY_KINDS,
    HERO,
    Attack,
    Kind,
    _default_attack,
    check_enemy_kinds,
)
from bot.game.quest.observation import (
    ALLY_FEATURES,
    ALLY_SLOTS,
    BOLT_FEATURES,
    BOLT_SLOTS,
    HERO_FEATURES,
    HERO_SLOTS,
    MECHANIC_PLACES,
    MECHANICS,
    QUEST_FEATURES,
    RANGE_PX,
    SELF_FEATURES,
    WALL_RANGE_PX,
    WALL_RAYS,
    WALL_STEP_PX,
    QuestObserver,
)
from bot.game.quest.party import HeroSettings, ScriptedHero
from bot.game.quest.scoring import QuestRewardConfig, QuestScorer
from bot.game.quest.state import QuestState, parse_quest_state
from bot.gym.quest_env import make_party, quest_env
from bot.gym.stepped_env import SteppedEnvError, SteppedVecEnv
from bot.training.orchestrator import EnvSpec, TrainingOrchestrator
from bot.training.orchestrator_config import OrchestratorConfig
from bot.training.registry import ModelRegistry
from tests.conftest import REPO_ROOT
from tests.unit.fake_quest_server import (
    ARCHER,
    ARENA_WALLS,
    BRUTE,
    ENEMIES,
    SKELETON,
    FakeQuestServer,
    actor_state,
    wall_state,
)

URL = "http://test"
STAND = np.zeros((1, 3), dtype=np.int64)
HEROES = ["hero-b", "hero-a"]
"""In the order they joined, which is not that of their IDs."""

LEARNABLE = ("skeleton", "archer", "brute", "shieldbearer")

HERO_PART = SELF_FEATURES
ALLY_PART = HERO_PART + HERO_SLOTS * HERO_FEATURES
BOLT_PART = ALLY_PART + ALLY_SLOTS * ALLY_FEATURES
WALL_PART = BOLT_PART + BOLT_SLOTS * BOLT_FEATURES
VISIBLE = HERO_FEATURES - 1
"""The place of a hero's "no wall is between" among its features."""


def _state(
    actors: dict[str, dict[str, Any]] | None = None,
    extra: dict[str, dict[str, Any]] | None = None,
) -> QuestState:
    """The arena with a party, some fields of some actors changed."""
    ours = actors or {}
    objects = {
        hero: actor_state("hero", hero, **{"y": 270.0 + 60 * i} | ours.get(hero, {}))
        for i, hero in enumerate(HEROES)
    }
    for enemy, fields in ENEMIES.items():
        objects[enemy] = actor_state("enemy", enemy, **fields | ours.get(enemy, {}))
    objects |= ARENA_WALLS | (extra or {})
    return parse_quest_state(dict(sorted(objects.items())), HEROES, None, (800, 600))


def _env(
    server: FakeQuestServer, kinds: list[str] | None = None, **settings: Any
) -> SteppedVecEnv:
    settings = {"num_envs": 1, "seed": 0, "opponent": "stationary"} | settings
    return quest_env(Quest(kinds), http_url=URL, transport=server.transport, **settings)


class TestKinds:
    def test_numbers_are_the_servers(self) -> None:
        """AC2.5: bot2's copies of the kinds and the items are the server's."""
        files = {}
        for name in ("kinds.json", "items.json"):
            files[name] = json.loads(
                (REPO_ROOT / "backend/pkg/quest" / name).read_text("utf-8")
            )
            source = Path(REPO_ROOT / "bot2/src/bot/game/quest" / name)
            assert json.loads(source.read_text("utf-8")) == files[name]
        theirs, items = files["kinds.json"], files["items.json"]
        # A hero has the sword of the attack set melee until it equips an item
        sword = items["attackSets"]["melee"]["primary"] | {"damage": 25}
        assert list(ENEMY_KINDS) == [entry["kind"] for entry in theirs["enemies"]]
        for entry in [theirs["hero"], *theirs["enemies"]]:
            kind = HERO if entry["kind"] == "hero" else ENEMY_KINDS[entry["kind"]]
            attacks = entry.get("attacks") or [entry.get("attack", sword)]
            assert (kind.max_health, kind.radius_px, kind.speed_px_per_sec) == (
                entry["maxHealth"],
                entry["radiusPx"],
                entry["speedPxPerSec"],
            )
            assert kind.script_only == entry.get("scriptOnly", False)
            assert kind.attack == kind.attacks[0]
            for ours, attack in zip(kind.attacks, attacks, strict=True):
                assert (ours.mechanic, ours.damage) == (
                    attack["mechanic"],
                    attack["damage"],
                )
                assert ours.windup_ms == attack["windupMs"]
                assert ours.recovery_ms == attack["recoveryMs"]
                assert ours.reach_px == attack.get("reachPx", 0)
                assert ours.bolt_speed_px_per_sec == attack.get("boltSpeedPxPerSec", 0)
                assert ours.charge_ms == attack.get("chargeMs", 0)

    def test_hero_has_the_sword(self) -> None:
        """AC1.7: with the mean of its damage."""
        sword = HERO.attack
        assert (sword.damage, sword.windup_ms, sword.recovery_ms, sword.reach_px) == (
            25,
            140,
            260,
            34,
        )

    def test_weapon_replaces_numbers_of_its_set(self) -> None:
        items = json.loads(
            (REPO_ROOT / "backend/pkg/quest/items.json").read_text("utf-8")
        )
        attack = _default_attack(items | {"defaultWeapon": "greatsword"})
        assert attack == {
            "mechanic": "sweep",
            "damage": 70,
            "windupMs": 350,
            "recoveryMs": 650,
            "reachPx": 60,
            "halfArcRad": 1.3,
        }

    def test_every_mechanic_has_a_place(self) -> None:
        assert {k.attack.mechanic for k in ENEMY_KINDS.values()} <= set(MECHANICS)
        assert len(MECHANICS) <= MECHANIC_PLACES

    def test_kinds_of_a_config(self) -> None:
        assert check_enemy_kinds(None) == LEARNABLE
        assert check_enemy_kinds(["brute", "skeleton"]) == ("skeleton", "brute")
        with pytest.raises(ValueError, match="twice"):
            check_enemy_kinds(["brute", "brute"])

    def test_script_only_kind_cannot_learn(self) -> None:
        """AC1.3 of issue #49 and AC1.5 of issue #67: by default everything but the
        marauder, the hunter and the bosses learns, and a config that names one is
        refused."""
        assert ENEMY_KINDS["marauder"].script_only
        assert ENEMY_KINDS["hunter"].script_only
        assert ENEMY_KINDS["warden"].script_only
        assert ENEMY_KINDS["osk"].script_only
        assert Quest().enemy_kinds == LEARNABLE
        with pytest.raises(ValueError, match="'marauder' only follows a script"):
            OrchestratorConfig(game="quest", enemy_kinds=["skeleton", "marauder"])
        with pytest.raises(ValueError, match="'hunter' only follows a script"):
            OrchestratorConfig(game="quest", enemy_kinds=["hunter"])
        with pytest.raises(ValueError, match="'warden' only follows a script"):
            OrchestratorConfig(game="quest", enemy_kinds=["skeleton", "warden"])
        with pytest.raises(ValueError, match="'osk' only follows a script"):
            OrchestratorConfig(game="quest", enemy_kinds=["osk"])

    def test_attack_that_a_state_names(self) -> None:
        """A boss has two attacks, and any other kind has one, which no state names."""
        warden, brute = ENEMY_KINDS["warden"], ENEMY_KINDS["brute"]
        assert [attack.mechanic for attack in warden.attacks] == ["sweep", "charge"]
        assert warden.attack_with("charge").damage == 40
        assert warden.attack_with("sweep").damage == 30
        assert ENEMY_KINDS["osk"].attack_with("sweep").damage == 40
        assert brute.attack_with("") == brute.attack == brute.attacks[0]

    def test_shipped_config_trains_on_the_three_older_kinds(self) -> None:
        """AC1.7 of issue #33: a shieldbearer is never drawn as the learner, and a learner
        sees it."""
        config = OrchestratorConfig.from_yaml(REPO_ROOT / "bot2/config/quest.yaml")
        assert config.enemy_kinds == ["skeleton", "archer", "brute"]
        quest = Quest(config.enemy_kinds)
        guard = {"kind": "shieldbearer", "act": "guard", "st": 100, "mst": 100}
        shieldbearer = actor_state("enemy", "enemy-9-9", x=400.0, y=300.0, **guard)
        state = _state(extra={"enemy-9-9": shieldbearer})
        assert "enemy-9-9" in state.enemies
        rng = np.random.default_rng(0)
        assert {quest.draw_learner(state, rng) for _ in range(60)} == set(ENEMIES)
        # Beside two others: without it the third place is empty
        third = ALLY_PART + 2 * ALLY_FEATURES
        assert QuestObserver().build(state, BRUTE, 0.0)[third] == 1
        assert QuestObserver().build(_state(), BRUTE, 0.0)[third] == 0

    def test_learner_beside_a_script_only_kind(self) -> None:
        """A marauder is never drawn as the learner, and a learner sees it."""
        state = _state({SKELETON: {"kind": "marauder", "name": "Marauder"}})
        rng = np.random.default_rng(0)
        assert {Quest().draw_learner(state, rng) for _ in range(50)} == {ARCHER, BRUTE}
        assert QuestObserver().build(state, BRUTE, 0.0)[ALLY_PART] == 1


class TestObservation:
    def test_name_of_the_kind_is_not_observed(self) -> None:
        """AC2.5: kinds that differ only in their names look the same."""
        ghoul = dataclasses.replace(ENEMY_KINDS["skeleton"], kind="ghoul", name="Ghoul")
        observer = QuestObserver({**ENEMY_KINDS, "ghoul": ghoul})
        skeleton = observer.build(_state(), SKELETON, 0.0)
        renamed = observer.build(
            _state({SKELETON: {"kind": "ghoul", "name": "Ghoul"}}), SKELETON, 0.0
        )
        np.testing.assert_array_equal(skeleton, renamed)

        stronger = dataclasses.replace(ghoul, max_health=200)
        other = QuestObserver({**ENEMY_KINDS, "ghoul": stronger}).build(
            _state({SKELETON: {"kind": "ghoul"}}), SKELETON, 0.0
        )
        assert not np.array_equal(skeleton, other)

    def test_a_kind_that_the_script_uses_otherwise_looks_the_same(self) -> None:
        """How near the server's script goes is not a number of the enemy."""
        archer = ENEMY_KINDS["archer"]
        attack = dataclasses.replace(archer.attack, start_px=1, keep_away_px=1)
        kinds = {
            **ENEMY_KINDS,
            "archer": dataclasses.replace(archer, attack=attack),
        }
        np.testing.assert_array_equal(
            QuestObserver().build(_state(), ARCHER, 0.0),
            QuestObserver(kinds).build(_state(), ARCHER, 0.0),
        )

    def test_shape_and_range(self) -> None:
        observer = QuestObserver()
        observation = observer.build(_state(), BRUTE, 0.0)
        assert observation.shape == (QUEST_FEATURES,)
        assert observer.observation_space().contains(observation)
        assert QUEST_FEATURES == WALL_PART + WALL_RAYS
        assert list(observation[:MECHANIC_PLACES]) == [0, 0, 1, 0, 0, 0, 0, 0]

    def test_every_value_stays_in_range(self) -> None:
        """Also with numbers of kinds beyond today's."""
        huge = Kind("huge", "Huge", 9999, 99, 999, Attack("sweep", 999, 9999, 9999))
        observer = QuestObserver({**ENEMY_KINDS, "huge": huge})
        state = _state({BRUTE: {"kind": "huge", "dx": 9999.0, "dy": -9999.0}})
        assert observer.observation_space().contains(observer.build(state, BRUTE, 0))

    def test_the_learners_own_attack(self) -> None:
        state = _state({SKELETON: {"eng": True, "sw": "recovery"}})
        observation = QuestObserver().build(state, SKELETON, 0.0)
        # Then come where it looks and its velocity
        engaged_and_swing = slice(SELF_FEATURES - 8, SELF_FEATURES - 4)
        assert list(observation[engaged_and_swing]) == [1, 0, 0, 1]
        at_rest = QuestObserver().build(_state(), SKELETON, 0.0)
        assert not at_rest[engaged_and_swing].any()

    def test_heroes_nearest_first(self) -> None:
        state = _state({"hero-a": {"x": 460.0, "y": 310.0, "h": 50, "sw": "windup"}})
        observation = QuestObserver().build(state, SKELETON, 0.0)
        near = observation[HERO_PART : HERO_PART + HERO_FEATURES]
        assert near[0] == 1
        assert near[1] == pytest.approx(-50 / RANGE_PX)
        assert near[3] == pytest.approx(50 / RANGE_PX)
        assert near[4] == pytest.approx(0.5)
        assert list(near[9:12]) == [1, 0, 0]
        empty = observation[HERO_PART + 2 * HERO_FEATURES : ALLY_PART]
        assert not empty.any()

    def test_hero_behind_a_wall_is_observed(self) -> None:
        """A living hero is there with a wall between; only "visible" changes."""
        wall = {"wall-x": wall_state("wall-x", 380, 20, 20, 560)}
        observer = QuestObserver()
        seen = observer.build(_state(), SKELETON, 0.0)
        hidden = observer.build(_state(extra=wall), SKELETON, 0.0)
        for slot in range(2):
            start = HERO_PART + slot * HERO_FEATURES
            assert seen[start + VISIBLE] == 1
            assert hidden[start + VISIBLE] == 0
            np.testing.assert_array_equal(
                seen[start : start + VISIBLE], hidden[start : start + VISIBLE]
            )

    def test_dead_hero_and_ally_are_not_observed(self) -> None:
        state = _state(
            {HEROES[0]: {"dead": True}, ARCHER: {"dead": True}, BRUTE: {"eng": True}}
        )
        observation = QuestObserver().build(state, SKELETON, 0.0)
        assert observation[HERO_PART] == 1
        assert observation[HERO_PART + HERO_FEATURES] == 0
        assert observation[ALLY_PART] == 1
        assert observation[ALLY_PART + 7] == 1  # the brute is engaged
        assert observation[ALLY_PART + ALLY_FEATURES] == 0

    def test_bolts_and_walls(self) -> None:
        bolt = {
            "id": "bolt-1",
            "objectType": "bolt",
            "x": 410.0,
            "y": 310.0,
            "dx": 320.0,
            "dy": 0.0,
            "dir": 0.0,
            "rad": 5.0,
            "fac": "monsters",
        }
        state = _state({SKELETON: {"x": 700.0}}, {"bolt-1": bolt})
        observation = QuestObserver().build(state, SKELETON, 0.0)
        assert observation[BOLT_PART] == 1
        assert observation[BOLT_PART + 1] == pytest.approx(-290 / RANGE_PX)
        assert observation[BOLT_PART + BOLT_FEATURES] == 0
        # The right wall begins 80 px to the right, 75 px of the way there are free,
        # and no wall is near to the left, above or below
        rays = observation[WALL_PART:]
        assert rays[0] == (80 - WALL_STEP_PX) / WALL_RANGE_PX
        assert rays[4] == rays[8] == rays[12] == 1

    def test_items_and_bolts_of_heroes_change_nothing(self) -> None:
        """AC1.6 of issue #26, with every enemy and beside a bolt of an enemy."""
        bolt = {
            "objectType": "bolt",
            "x": 410.0,
            "y": 310.0,
            "dx": 320.0,
            "dy": 0.0,
            "rad": 5.0,
        }
        theirs = {"bolt-1": bolt | {"fac": "monsters"}}
        item = {"objectType": "item", "kind": "bow", "x": 420.0, "y": 310.0}
        ours = {
            "bolt-2": bolt | {"fac": "heroes", "x": 430.0},
            "item-3-4": item | {"own": ""},
            "item-5-6": item | {"kind": "longsword", "own": HEROES[0]},
        }
        armed = {HEROES[0]: {"wpn": "bow", "eq": "item-3-4"}}
        for enemy in ENEMIES:
            for bolts in ({}, theirs):
                np.testing.assert_array_equal(
                    QuestObserver().build(_state(armed, bolts | ours), enemy, 0.0),
                    QuestObserver().build(_state({}, bolts), enemy, 0.0),
                )

    def test_equal_distances_keep_the_order_of_joining(self) -> None:
        """The random IDs of heroes decide nothing."""
        at = {"x": 460.0, "y": 310.0}
        state = _state({"hero-b": at | {"h": 10}, "hero-a": at | {"h": 90}})
        observation = QuestObserver().build(state, SKELETON, 0.0)
        assert observation[HERO_PART + 4] == pytest.approx(0.1)


class TestWalls:
    def test_map_larger_than_the_screen(self) -> None:
        """The walls reach as far as the map, not as far as the screen."""
        walls = {
            "wall-right": wall_state("wall-right", 1980, 0, 20, 1500),
            "wall-bottom": wall_state("wall-bottom", 0, 1480, 2000, 20),
            "wall-inside": wall_state("wall-inside", 1500, 1000, 20, 100),
        }
        at = {"x": 1400.0, "y": 1050.0}
        state = _state({SKELETON: at, HEROES[0]: at | {"y": 900.0}}, walls)
        assert state.walls.is_free(1400, 1050, 1400, 900)
        assert not state.walls.is_free(1400, 1050, 1600, 1050)
        assert state.walls.solid(np.array([2001.0]), np.array([700.0])).all()
        observation = QuestObserver().build(state, SKELETON, 0.0)
        assert observation[HERO_PART + VISIBLE] == 1
        rays = observation[WALL_PART:]
        assert rays[0] == (100 - WALL_STEP_PX) / WALL_RANGE_PX
        assert rays[4] == rays[8] == rays[12] == 1

    def test_closed_gate_is_a_wall_until_it_opens(self) -> None:
        """Issue #66, also with a `previous` state and without the blocks again."""
        # Right of the skeleton at (400, 310), with a hero at the other side
        closed = wall_state("gate-1", 480, 250, 20, 120) | {
            "objectType": "gate",
            "open": False,
        }
        hero = {HEROES[0]: {"x": 560.0, "y": 310.0}, SKELETON: {"x": 400.0, "y": 310.0}}
        shut = _state(hero, {"gate-1": closed})
        assert not shut.walls.is_free(400, 310, 560, 310)
        assert QuestObserver().build(shut, SKELETON, 0.0)[HERO_PART + VISIBLE] == 0

        def after(previous: QuestState, gate: dict[str, Any]) -> QuestState:
            objects = {i: actor_state("hero", i) for i in HEROES} | {"gate-1": gate}
            return parse_quest_state(objects, HEROES, previous, (800, 600))

        assert after(shut, closed).walls is shut.walls
        opened = after(shut, closed | {"open": True})
        assert opened.walls.is_free(400, 310, 560, 310)
        # The blocks are walls as before
        assert not opened.walls.is_free(400, 310, 400, 5)
        assert after(opened, closed | {"open": True}).walls is opened.walls
        assert not after(opened, closed).walls.is_free(400, 310, 560, 310)


class TestControls:
    def test_every_decision_sends_every_key(self) -> None:
        """Whatever the server held before."""
        quest = Quest()
        wanted = quest.controls_from_action([2, 4, 1])
        events = quest.map_controls(wanted, wanted, _state(), BRUTE, 0.0)
        assert events == [
            {"type": "key", "key": "W", "isDown": False},
            {"type": "key", "key": "A", "isDown": False},
            {"type": "key", "key": "S", "isDown": True},
            {"type": "key", "key": "D", "isDown": True},
            {"type": "direction", "direction": pytest.approx(math.pi / 2)},
            {"type": "key", "key": "SPACE", "isDown": True},
        ]
        assert not any(e.get("isDown") for e in control_events(QuestControls()))

    def test_walk_towards(self) -> None:
        assert walk_towards(0, 0) == 0
        for walk in range(1, 9):
            angle = (walk - 1) * math.pi / 4
            assert walk_towards(math.cos(angle), math.sin(angle)) == walk

    @pytest.mark.parametrize("action", [[9, 0, 0], [0, 16, 0], [0, 0, 2], [0, 0]])
    def test_unknown_action(self, action: list[int]) -> None:
        with pytest.raises(ValueError, match="MultiDiscrete"):
            Quest().controls_from_action(action)


class TestScoring:
    def _score(self, *steps: dict[str, dict[str, int]]) -> list[Any]:
        scorer = QuestScorer(QuestRewardConfig(1.0, 2.0, -3.0), max_steps=3)
        state = _state()
        zero = {"kills": 0, "deaths": 0, "damage": 0}
        actors = [*HEROES, *ENEMIES]
        scorer.reset(state, dict.fromkeys(actors, zero), Seats(BRUTE, tuple(HEROES)))
        scores = [
            scorer.score(state, {a: zero | step.get(a, {}) for a in actors})
            for step in steps
        ]
        self.info = scorer.episode_info()
        return scores

    def test_reward(self) -> None:
        """Damage per full health of a hero, kills, and nothing for the others'."""
        first, second = self._score(
            {BRUTE: {"damage": 35}, ARCHER: {"damage": 15, "kills": 1}},
            {BRUTE: {"damage": 70, "kills": 1}, HEROES[0]: {"deaths": 1}},
        )
        assert first.reward == pytest.approx(0.35)
        assert second.reward == pytest.approx(0.35 + 2)
        assert not second.terminated and second.died == {HEROES[0]}

    def test_win_whoever_killed_the_party(self) -> None:
        dead = {"deaths": 1}
        [score] = self._score({HEROES[0]: dead, HEROES[1]: dead})
        assert (score.terminated, score.reason) == (True, "heroes_dead")
        assert (self.info["outcome"], self.info["kind"]) == ("win", "brute")

    def test_loss_also_in_the_step_the_party_dies(self) -> None:
        dead = {"deaths": 1}
        [score] = self._score({HEROES[0]: dead, HEROES[1]: dead, BRUTE: dead})
        assert (score.terminated, score.reward) == (True, -3)
        assert (self.info["outcome"], self.info["deaths"]) == ("loss", 1)

    def test_draw_at_the_step_limit(self) -> None:
        *_, last = self._score({}, {}, {ARCHER: {"deaths": 1}})
        assert (last.terminated, last.truncated) == (False, True)
        assert self.info["outcome"] == "draw"


class TestScriptedHero:
    def _hero(self, dodge_share: float = 1.0) -> ScriptedHero:
        hero = ScriptedHero(HEROES[0], np.random.default_rng(0))
        hero.settings = HeroSettings(dodge_share, reaction_ms=100, strike_room_px=5)
        return hero

    @staticmethod
    def _down(events: list[dict[str, Any]]) -> set[str]:
        return {e["key"] for e in events if e.get("isDown")}

    def test_walks_to_the_nearest_enemy(self) -> None:
        state = _state({HEROES[0]: {"x": 200.0, "y": 310.0}})
        assert self._down(self._hero().decide(state, 0)) == {"D"}

    def test_strikes_in_reach(self) -> None:
        state = _state({HEROES[0]: {"x": 510.0, "y": 270.0}})
        look, strike = self._hero().decide(state, 0)
        assert look["direction"] == pytest.approx(math.pi / 2)
        assert strike == {"type": "key", "key": "SPACE", "isDown": True}

    def test_stands_while_a_strike_does_not_begin(self) -> None:
        """Without stamina no blow stops the hero, so it lets go of its keys."""
        hero = self._hero()
        far = _state({HEROES[0]: {"x": 200.0, "y": 310.0}})
        assert self._down(hero.decide(far, 0)) == {"D"}
        near = _state({HEROES[0]: {"x": 510.0, "y": 270.0}})
        release = {"type": "key", "key": "D", "isDown": False}
        assert release not in hero.decide(near, 100)
        assert release in hero.decide(near, 200)
        assert self._down(hero.decide(near, 300)) == {"SPACE"}
        assert self._down(hero.decide(far, 400)) == {"D"}

        # A blow that begins stops it, and it keeps its keys
        swinging = {"x": 510.0, "y": 270.0, "sw": "recovery"}
        assert release not in hero.decide(near, 500)
        assert hero.decide(_state({HEROES[0]: swinging}), 600) == []
        assert release not in hero.decide(near, 700)

    def test_steps_aside_from_a_wind_up(self) -> None:
        """Out of a sweep's reach, and to the side of a charge's way."""
        near = {"x": 470.0, "y": 310.0}
        state = _state({HEROES[0]: near, SKELETON: {"sw": "windup", "dir": math.pi}})
        hero = self._hero()
        hero.decide(state, 0)
        assert self._down(hero.decide(state, 100)) == {"A"}
        unwary = self._hero(dodge_share=0.0)
        unwary.decide(state, 0)
        assert self._down(unwary.decide(state, 100)) == {"SPACE"}

        ahead = {"x": 400.0, "y": 420.0}
        state = _state({HEROES[0]: ahead, BRUTE: {"sw": "windup", "dir": math.pi}})
        hero = self._hero()
        hero.decide(state, 0)
        assert self._down(hero.decide(state, 100)) == {"S"}

    def test_steps_aside_from_either_attack_of_the_warden(self) -> None:
        """Out of the reach of its sweep, and to the side of the way of its charge."""
        for mechanic, x, keys in (("sweep", 470.0, {"A"}), ("charge", 320.0, {"S"})):
            warden = {"kind": "warden", "rad": 26, "sw": "windup", "dir": math.pi}
            hero_at = {"x": x, "y": 310.0 if mechanic == "sweep" else 320.0}
            state = _state(
                {HEROES[0]: hero_at, SKELETON: warden | {"atk": mechanic}},
            )
            hero = self._hero()
            hero.decide(state, 0)
            assert self._down(hero.decide(state, 100)) == keys, mechanic

    def test_steps_aside_from_a_shot(self) -> None:
        """Out of the way of the bolt, which goes farther than a brute charges. Off that
        way the hero goes on to the archer, with the keys that it holds already."""
        aim = {ARCHER: {"sw": "windup", "dir": math.pi}}
        brute = ENEMY_KINDS["brute"].attack
        x = 490.0 - 330
        assert 330 > brute.charge_speed_px_per_sec * brute.charge_ms / 1000 + 50
        assert 330 < ENEMY_KINDS["archer"].attack.bolt_range_px
        for y, keys in ((195.0, {"S"}), (185.0, {"W"}), (230.0, set())):
            state = _state(aim | {HEROES[0]: {"x": x, "y": y}})
            hero = self._hero()
            hero.decide(state, 0)
            assert self._down(hero.decide(state, 100)) == keys, y

    def test_walks_around_a_wall(self) -> None:
        wall = {"wall-x": wall_state("wall-x", 230, 200, 20, 200)}
        state = _state({HEROES[0]: {"x": 205.0, "y": 310.0}}, wall)
        assert "D" not in self._down(self._hero().decide(state, 0))

    def test_settings_come_from_the_seed(self) -> None:
        def settings(seed: int, episode: int) -> list[HeroSettings]:
            party = make_party("scripted_hero", seed)
            drawn = []
            for seat, player in enumerate(party):
                for _ in range(episode + 1):
                    player.reset([0])
                player([_state()], [HEROES[seat]], [0])
                drawn.append(player._heroes[0].settings)  # ty: ignore[missing-attribute]
            return drawn

        assert settings(1, 0) == settings(1, 0)
        assert len({*settings(1, 0), *settings(1, 1), *settings(2, 0)}) == 6

    def test_unknown_party(self) -> None:
        with pytest.raises(ValueError, match="rule_based.*stationary, scripted_hero"):
            make_party("rule_based")


class TestQuestEnv:
    """The stepped environment with a learner that the map brings."""

    def test_the_players_are_the_party(self) -> None:
        server = FakeQuestServer()
        env = _env(server, ["archer"], num_envs=2)
        try:
            observations = env.reset()
            assert np.asarray(observations).shape == (2, QUEST_FEATURES)
            assert isinstance(env.game, DrawsLearner)
            for index in range(2):
                assert env.agent_id(index) == ARCHER
                assert len(server.hero_ids(index)) == 2
            creates = [b for path, b in server.requests if path == "/api/createGame"]
            assert [b["mapType"] for b in creates] == ["arena", "arena"]
            assert all(b["disableRespawn"] and b["stepped"] for b in creates)

            env.step(np.array([[1, 8, 1], [0, 0, 0]]))
            step = server.step_requests()[-1]["rooms"][0]
            assert step["playerToken"] == server.rooms[0].agent_token
            assert step["actions"][ARCHER] == control_events(QuestControls(1, 8, True))
        finally:
            env.close()

    def test_episode_ends_and_another_learner_is_drawn(self) -> None:
        server = FakeQuestServer()
        env = _env(server)
        try:
            env.reset()
            learners = set()
            for _ in range(20):
                learner = env.agent_id(0)
                learners.add(learner)
                server.kill_actor(0, learner)
                _, rewards, dones, infos = env.step(STAND)
                assert dones[0] and rewards[0] == -1
                assert infos[0]["episode"]["outcome"] == "loss"
                assert infos[0]["episode"]["kind"] == ENEMIES[learner]["kind"]
            assert learners == set(ENEMIES)
        finally:
            env.close()

    @pytest.mark.parametrize(
        "settings",
        [
            {"ticks_per_step": 7, "decision_steps": 3},
            {"ticks_per_step": 21},
        ],
    )
    def test_long_decision_interval_is_refused(self, settings: dict[str, int]) -> None:
        """AC2.6: 21 ticks are above the limit, 20 are not."""
        server = FakeQuestServer()
        with pytest.raises(ValueError, match=r"420 ms.*400 ms \(20 ticks\)"):
            _env(server, None, **settings)
        assert server.requests == []
        _env(server, ticks_per_step=4, decision_steps=5).close()

    @pytest.mark.parametrize(
        ("kinds", "message"),
        [(["dragon"], "'dragon' is not a kind"), ([], "at least one kind")],
    )
    def test_bad_kinds_are_refused(self, kinds: list[str], message: str) -> None:
        """AC2.6"""
        server = FakeQuestServer()
        with pytest.raises(ValueError, match=message):
            _env(server, kinds)
        assert server.requests == []

    def test_map_without_the_kinds(self) -> None:
        server = FakeQuestServer()
        server.extra_objects[0] = {
            BRUTE: actor_state("enemy", BRUTE, **ENEMIES[SKELETON])
        }
        env = _env(server, ["brute"])
        try:
            with pytest.raises(SteppedEnvError, match="room-0.*no enemy.*brute"):
                env.reset()
        finally:
            env.close()

    @staticmethod
    def _add_enemy(server: FakeQuestServer) -> None:
        fields = ENEMIES[BRUTE]
        server.extra_objects[0] = {"enemy-9-9": actor_state("enemy", "e", **fields)}

    @staticmethod
    def _leave_out_state(server: FakeQuestServer) -> None:
        server.left_out.add(BRUTE)

    @staticmethod
    def _leave_out_stats(server: FakeQuestServer) -> None:
        server.left_out_of_stats.add(BRUTE)

    BROKEN = pytest.mark.parametrize(
        ("break_server", "message"),
        [
            (_add_enemy, "room-0 reported enemy-9-9"),
            (_leave_out_state, f"room-0 returned no state for its learner {BRUTE}"),
            (_leave_out_stats, f"room-0 returned no stats for its learner {BRUTE}"),
        ],
    )

    @BROKEN
    def test_result_that_does_not_fit_the_room(
        self, break_server: Any, message: str
    ) -> None:
        """AC2.7"""
        server = FakeQuestServer()
        env = _env(server, ["brute"])
        try:
            env.reset()
            env.step(STAND)
            break_server(server)
            with pytest.raises(SteppedEnvError, match=message):
                env.step(STAND)
        finally:
            env.close()

    @BROKEN
    def test_such_a_result_stops_the_run(
        self, break_server: Any, message: str, tmp_path: Path
    ) -> None:
        """AC2.7: through the orchestrator, which registers no model."""
        server = FakeQuestServer()
        server.before_step[5] = lambda: break_server(server)

        def factory(config: OrchestratorConfig, spec: EnvSpec) -> SteppedVecEnv:
            return _env(server, config.enemy_kinds, opponent=spec.opponent)

        config = OrchestratorConfig(
            game="quest",
            enemy_kinds=["brute"],
            opponent="scripted_hero",
            num_envs=1,
            total_timesteps=64,
            ppo_config=PPOConfig(core=PPOCoreConfig(n_steps=32, batch_size=32)),
            checkpoint_dir=str(tmp_path / "checkpoints"),
            registry_path=str(tmp_path / "registry"),
            seed=0,
        )

        async def train() -> None:
            async with TrainingOrchestrator(config, factory) as orchestrator:
                await orchestrator.train()

        with pytest.raises(SteppedEnvError, match=message):
            asyncio.run(train())
        assert ModelRegistry(tmp_path / "registry").list_models() == []
