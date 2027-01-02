"""Integration tests for the stepped vector environment against a real server.

The server must run with TRAINING_STEP_API_ENABLED=true (`task compose LOGIN=false` sets it). What
the environment does with any game is tested here in rooms of the quest; what an enemy
of the quest does in them is in test_quest_env.py.
"""

import time
from collections.abc import Mapping, Sequence
from typing import Any

import httpx
import numpy as np
import pytest

from bot.game.quest import Quest
from bot.game.quest.state import QuestState
from bot.gym.quest_env import quest_env
from bot.models import RoomSettings, ScenarioSpec
from bot.models.constants import DEFAULT_TICKS_PER_STEP, TICK_MS
from tests.conftest import requires_server, unique_room_name

THROUGHPUT_ENVS = 8
THROUGHPUT_STEPS = 2_000
THROUGHPUT_FLOOR = 1_000
"""Env-steps per second the environment must sustain (AC1.4)."""

SCENARIO_ENVS = 4
SCENARIO_EPISODES = 8
SCENARIO_EPISODE_STEPS = 25
"""Server steps before a draw: 2 s, so the rooms end their episodes quickly."""


def _training_room_ids(server_url: str) -> set[str]:
    sessions = httpx.get(f"{server_url}/api/training/sessions", timeout=10.0).json()
    return {session["roomId"] for session in sessions["sessions"]}


def _random_actions(rng: np.random.Generator, *shape: int) -> np.ndarray:
    return rng.integers(0, Quest.action_dims, size=(*shape, len(Quest.action_dims)))


@pytest.mark.integration
class TestSteppedEnvBehaviour:
    """What the server does when driven through the environment."""

    @requires_server
    def test_decision_steps_step_rooms_through_an_episode(
        self, server_url: str
    ) -> None:
        """AC1.8 of #413: with 3 decision steps every env step that does not end
        an episode raises each room's sim time by 3 server steps, and an episode
        ends on a server step inside a decision."""
        # 61 server steps: the limit falls on the first server step of a decision,
        # before the heroes, who stand still, can be dead.
        max_steps = 61
        env = quest_env(
            Quest(),
            num_envs=2,
            http_url=server_url,
            opponent="stationary",
            seed=4,
            decision_steps=3,
            max_episode_steps=max_steps,
            room_name_prefix=unique_room_name("Decisions"),
        )
        rng = np.random.default_rng(0)
        try:
            env.reset()
            ended: list[dict[str, Any]] = []
            decision_ms = 3 * DEFAULT_TICKS_PER_STEP * TICK_MS
            for _ in range(25):
                before = [env.sim_time_ms(i) for i in range(2)]
                _, _, dones, infos = env.step(_random_actions(rng, 2))
                for i in range(2):
                    if dones[i]:
                        ended.append(infos[i]["episode"])
                    else:
                        assert env.sim_time_ms(i) - before[i] == decision_ms
            # Both rooms reached the limit inside their 21st decision.
            assert [episode["l"] for episode in ended] == [max_steps, max_steps]
        finally:
            env.close()

    @requires_server
    def test_close_removes_the_rooms(self, server_url: str) -> None:
        """A closed env leaves no room on the server, where rooms are limited."""
        env = quest_env(Quest(), num_envs=2, http_url=server_url, seed=0)
        try:
            env.reset()
            room_ids = {room.room_id for room in env._rooms}
            assert room_ids <= _training_room_ids(server_url)
        finally:
            env.close()
        assert not room_ids & _training_room_ids(server_url)

    @requires_server
    def test_blocks_are_in_the_reset_step_only(self, server_url: str) -> None:
        """#421: the server's answer to a reset carries the map's blocks, and those to
        the steps after it do not, so the environment has to keep them."""
        seen: list[set[str]] = []

        class Watched(Quest):
            def parse_state(
                self,
                objects: Mapping[str, Any],
                player_ids: Sequence[str],
                previous: QuestState | None,
                canvas_size: tuple[int, int],
            ) -> QuestState:
                seen.append({state["objectType"] for state in objects.values()})
                return super().parse_state(objects, player_ids, previous, canvas_size)

        env = quest_env(Watched(), num_envs=1, http_url=server_url, seed=0)
        try:
            env.reset()
            assert "block" in seen[-1]
            seen.clear()
            rng = np.random.default_rng(0)
            for _ in range(5):
                env.step(_random_actions(rng, 1))
        finally:
            env.close()
        assert len(seen) >= 5
        assert all("block" not in types and "hero" in types for types in seen), seen

    @requires_server
    def test_map_reaches_the_rooms(self, server_url: str) -> None:
        """#423 AC4.1: rooms created with the settings' map are of its size, and their
        episodes name it, across an episode's end."""
        env = quest_env(
            Quest(),
            num_envs=2,
            http_url=server_url,
            opponent="stationary",
            seed=0,
            room_settings=RoomSettings(map_types=["vale"]),
            max_episode_steps=20,
            room_name_prefix=unique_room_name("RoomSettings"),
        )
        rng = np.random.default_rng(0)
        episodes: list[dict[str, Any]] = []
        try:
            env.reset()
            for _ in range(50):
                _, _, dones, infos = env.step(_random_actions(rng, 2))
                episodes += [infos[i]["episode"] for i in np.flatnonzero(dones)]
                for room in env._rooms:
                    state = env._state(room)
                    actors = [*state.heroes.values(), *state.enemies.values()]
                    # The arena ends at 800
                    assert max(actor.x for actor in actors) > 800
        finally:
            env.close()
        assert len(episodes) >= 4
        assert all(e["scenario"] == {"map": "vale"} for e in episodes)


@pytest.mark.integration
@pytest.mark.slow  # It measures speed, so it needs the machine to itself
class TestThroughput:
    """The environment meets its throughput floor against a local server."""

    @requires_server
    def test_random_actions_sustain_floor(self, server_url: str) -> None:
        """AC1.4: 8 envs with random actions make at least 1,000 env-steps/s."""
        env = quest_env(Quest(), num_envs=THROUGHPUT_ENVS, http_url=server_url, seed=0)
        actions = _random_actions(
            np.random.default_rng(0), THROUGHPUT_STEPS, THROUGHPUT_ENVS
        )
        try:
            env.reset()
            episodes = 0
            start = time.perf_counter()
            for step_actions in actions:
                _, _, dones, _ = env.step(step_actions)
                episodes += int(dones.sum())
            elapsed = time.perf_counter() - start
        finally:
            env.close()

        rate = THROUGHPUT_STEPS * THROUGHPUT_ENVS / elapsed
        print(
            f"\n{THROUGHPUT_STEPS} vector steps x {THROUGHPUT_ENVS} envs in "
            f"{elapsed:.2f} s: {rate:,.0f} env-steps/s ({episodes} episodes ended)"
        )
        assert rate >= THROUGHPUT_FLOOR, f"{rate:,.0f} env-steps/s"


@pytest.mark.integration
class TestSteppedEnvScenarios:
    """Rooms draw their scenarios from a deck (#425 AC1.7)."""

    @requires_server
    def test_rooms_recreated_with_each_card(self, server_url: str) -> None:
        """Step 4 rooms that take a new card after every episode, through 8
        episodes: they play the server's maps, each episode is played in a new
        room, and the server never holds more than 4 of the env's rooms."""
        env = quest_env(
            Quest(),
            num_envs=SCENARIO_ENVS,
            http_url=server_url,
            opponent="stationary",
            seed=0,
            scenarios=ScenarioSpec(),
            scenario_episodes=1,
            max_episode_steps=SCENARIO_EPISODE_STEPS,
            room_name_prefix=unique_room_name("Scenarios"),
        )
        rng = np.random.default_rng(0)
        episodes: list[dict[str, Any]] = []
        created: set[str] = set()
        try:
            env.reset()
            created |= {room.room_id for room in env._rooms}
            while len(episodes) < SCENARIO_EPISODES:
                _, _, dones, infos = env.step(_random_actions(rng, SCENARIO_ENVS))
                episodes.extend(infos[i]["episode"] for i in np.flatnonzero(dones))
                created |= {room.room_id for room in env._rooms}
                held = created & _training_room_ids(server_url)
                assert len(held) <= SCENARIO_ENVS, (
                    f"the server holds {len(held)} of the env's rooms"
                )
            server_maps = set(env.map_types())
        finally:
            env.close()
        assert not created & _training_room_ids(server_url)

        maps = {episode["scenario"]["map"] for episode in episodes}
        assert (
            maps == server_maps == {"arena", "crypt", "moor", "parish", "ruins", "vale"}
        )
        # Every episode after a room's first was played in a room of its own.
        assert len(created) >= SCENARIO_ENVS + len(episodes)
