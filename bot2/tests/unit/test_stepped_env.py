"""Unit tests for the stepped vector environment, against an in-memory server."""

import hashlib
import json
from collections.abc import Sequence
from typing import Any

import httpcore
import httpx
import numpy as np
import pytest
from stable_baselines3.common.vec_env import VecEnv

from bot.gym.stepped_env import (
    TRAINING_STEP_API_FLAG,
    RoomStepError,
    SimTimeMismatchError,
    SteppedEnvError,
    SteppedVecEnv,
    TrainingStepAPIDisabledError,
    _CoalescingStream,
    derive_seed,
)
from bot.models import RoomSettings
from bot.models.scenarios import (
    Scenario,
    ScenarioDeck,
    ScenarioSpec,
    build_scenarios,
)
from bot.training.orchestrator_config import OrchestratorConfig
from tests.unit.fake_training_server import (
    MAPS,
    START_SIM_TIME_MS,
    FakeTrainingServer,
)
from tests.unit.toy_game import (
    ACTION_DIMS,
    HOP,
    HOPS,
    IDLE,
    LEFT,
    RIGHT,
    WALK_RIGHT,
    ToyControls,
    ToyEnd,
    ToyGame,
    ToyObserver,
    ToyReward,
    ToyState,
    actions,
)

NUM_ENVS = 8
REWARDS = ToyReward(kill=2.0, death=-1.5, step=-0.01)
HOLD = (2, 1)
"""The action that walks right and hops."""

GOES_ON = ToyEnd(one_life=False)
"""Only the step limit ends an episode."""

MOVE, HOPPED, WAIT = 1, 2, 3
"""The places of the observation after the way to the nearest player."""


def make_env(
    server: FakeTrainingServer,
    num_envs: int = NUM_ENVS,
    **kwargs: object,
) -> SteppedVecEnv:
    options: dict[str, object] = {"seed": 0, "game": ToyGame(), **kwargs}
    return SteppedVecEnv(
        num_envs=num_envs,
        http_url="http://fake",
        transport=server.transport,
        **options,  # ty: ignore[invalid-argument-type]
    )


class RecordingOpponent:
    """Sends one event in every room; records its calls and resets."""

    def __init__(self, event: str = "left") -> None:
        self.event = event
        self.calls: list[tuple[int, list[str], list[int]]] = []
        self.resets: list[list[int]] = []

    def __call__(
        self,
        states: Sequence[ToyState],
        player_ids: Sequence[str],
        sim_times_ms: Sequence[int],
    ) -> list[list[str]]:
        self.calls.append((len(states), list(player_ids), list(sim_times_ms)))
        return [[self.event] for _ in states]

    def reset(self, env_indices: Sequence[int]) -> None:
        self.resets.append(list(env_indices))


def idle_actions(num_envs: int = NUM_ENVS) -> np.ndarray:
    return actions(IDLE, num_envs)


def held_actions(num_envs: int = NUM_ENVS) -> np.ndarray:
    return actions(HOLD, num_envs)


class TestSteppedVecEnv:
    """The stepped environment's requests, auto-reset and errors."""

    def test_request_count_per_step(self) -> None:
        """AC1.1: one request per step, two when episodes end."""
        server = FakeTrainingServer()
        env = make_env(server, termination_config=ToyEnd())
        env.reset()
        assert len(server.step_requests()) == 1

        before = len(server.requests)
        env.step(idle_actions())
        assert len(server.requests) - before == 1

        server.kill_agent(2)
        server.kill_agent(5)
        before = len(server.requests)
        _, _, dones, _ = env.step(idle_actions())
        new_requests = server.requests[before:]
        assert len(new_requests) == 2
        assert [path for path, _ in new_requests] == ["/api/training/step"] * 2
        step_body, reset_body = (body for _, body in new_requests)
        assert len(step_body["rooms"]) == NUM_ENVS
        assert not any(entry.get("reset") for entry in step_body["rooms"])
        assert [entry["roomId"] for entry in reset_body["rooms"]] == [
            "room-2",
            "room-5",
        ]
        assert all(entry["reset"] for entry in reset_body["rooms"])
        assert dones.tolist() == [i in (2, 5) for i in range(NUM_ENVS)]

        before = len(server.requests)
        env.step(idle_actions())
        assert len(server.requests) - before == 1
        env.close()

    def test_same_step_autoreset_follows_sb3_convention(self) -> None:
        """AC1.2: the done step returns the new episode's first observation."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            termination_config=ToyEnd(max_steps=3),
        )
        env.reset()
        held = held_actions(2)

        env.step(held)
        server.kill_agent(1)
        raw_obs, _, dones, infos = env.step(held)
        obs = np.asarray(raw_obs)
        # Env 1 terminated on a death; env 0 runs on.
        assert dones.tolist() == [False, True]
        assert infos[1]["TimeLimit.truncated"] is False
        assert infos[1]["episode"]["deaths"] == 1
        terminal = infos[1]["terminal_observation"]
        assert terminal[[MOVE, HOPPED]].tolist() == [1.0, 1.0]
        assert obs[1][[MOVE, HOPPED]].tolist() == [0.0, 0.0]
        assert "terminal_observation" not in infos[0]

        raw_obs, _, dones, infos = env.step(held)
        obs = np.asarray(raw_obs)
        # Env 0 reaches the time limit at its third step.
        assert dones.tolist() == [True, False]
        assert infos[0]["TimeLimit.truncated"] is True
        assert infos[0]["termination_reason"] == "max_timesteps"
        assert infos[0]["episode"]["l"] == 3
        terminal = infos[0]["terminal_observation"]
        assert terminal.shape == env.observation_space.shape
        assert terminal[[MOVE, HOPPED]].tolist() == [1.0, 1.0]
        # The returned observation is the new episode's first: controls released.
        assert obs[0][[MOVE, HOPPED]].tolist() == [0.0, 0.0]
        assert not np.array_equal(obs[0], terminal)
        env.close()

    def test_spaces_match_outputs(self) -> None:
        """AC1.3: every observation lies in the space; every sampled action steps."""
        server = FakeTrainingServer(seed=7)
        server.random_states = True
        env = make_env(server, max_episode_steps=15)
        env.action_space.seed(0)
        obs = np.asarray(env.reset())
        assert obs.shape == (NUM_ENVS, ToyGame.observation_size)
        assert all(env.observation_space.contains(o) for o in obs)
        for _ in range(100):
            sampled = np.stack([env.action_space.sample() for _ in range(NUM_ENVS)])
            assert all(env.action_space.contains(a) for a in sampled)
            raw_obs, rewards, dones, infos = env.step(sampled)
            obs = np.asarray(raw_obs)
            assert obs.dtype == np.float32
            assert all(env.observation_space.contains(o) for o in obs)
            assert rewards.shape == (NUM_ENVS,)
            assert dones.shape == (NUM_ENVS,)
            for info in infos:
                if "terminal_observation" in info:
                    assert env.observation_space.contains(info["terminal_observation"])
        env.close()

    def test_room_error_raises(self) -> None:
        """AC2.1: a room's error code raises, naming the room and the code."""
        server = FakeTrainingServer()
        env = make_env(server)
        env.reset()
        server.room_errors[3] = ("not_found", "room not found")
        with pytest.raises(RoomStepError, match="room-3.*not_found"):
            env.step(idle_actions())
        env.close()

    def test_room_error_on_reset_raises(self) -> None:
        server = FakeTrainingServer()
        server.room_errors[0] = ("forbidden", "bad token")
        env = make_env(server, num_envs=2)
        with pytest.raises(RoomStepError, match="room-0.*forbidden"):
            env.reset()
        env.close()

    def test_transport_error_raises_without_retry(self) -> None:
        """AC2.2: a failed step raises at once, the request sent exactly once."""
        server = FakeTrainingServer()
        env = make_env(server)
        env.reset()
        sent = len(server.step_requests())
        server.fail_step_transport = True
        with pytest.raises(SteppedEnvError, match="Training step request failed"):
            env.step(idle_actions())
        assert len(server.step_requests()) - sent == 1

        sent = len(server.step_requests())
        server.step_status = 500
        with pytest.raises(SteppedEnvError, match="HTTP 500"):
            env.step(idle_actions())
        assert len(server.step_requests()) - sent == 1
        env.close()

    def test_sim_time_mismatch_raises(self) -> None:
        """AC2.3: a step that does not advance by one step raises with both values."""
        server = FakeTrainingServer()
        env = make_env(server, ticks_per_step=4)
        env.reset()
        previous = env.sim_time_ms(1)
        server.sim_time_skew_ms[1] = 20
        with pytest.raises(SimTimeMismatchError) as excinfo:
            env.step(idle_actions())
        message = str(excinfo.value)
        assert "room-1" in message
        assert str(previous + 80) in message
        assert str(previous + 100) in message
        env.close()

    def test_disabled_api_names_flag(self) -> None:
        """AC2.4: without the step API, reset fails naming the flag."""
        server = FakeTrainingServer()
        server.step_endpoint_missing = True
        env = make_env(server)
        with pytest.raises(TrainingStepAPIDisabledError, match=TRAINING_STEP_API_FLAG):
            env.reset()
        env.close()

        server = FakeTrainingServer()
        server.stepped_disabled = True
        env = make_env(server)
        with pytest.raises(TrainingStepAPIDisabledError, match=TRAINING_STEP_API_FLAG):
            env.reset()
        env.close()

    def test_rooms_created_once_with_seeded_stepped_rooms(self) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=3)
        env.reset()
        env.reset()
        creates = [body for path, body in server.requests if path == "/api/createGame"]
        joins = [body for path, body in server.requests if path == "/api/joinGame"]
        assert len(creates) == 3
        assert len(joins) == 3
        assert all(body["stepped"] and body["trainingMode"] for body in creates)
        assert [body["seed"] for body in creates] == [
            derive_seed(0, i, 0) for i in range(3)
        ]
        first_reset, second_reset = server.step_requests()
        assert [e["seed"] for e in first_reset["rooms"]] == [
            derive_seed(0, i, 0) for i in range(3)
        ]
        assert [e["seed"] for e in second_reset["rooms"]] == [
            derive_seed(0, i, 1) for i in range(3)
        ]
        env.close()

    def test_step_carries_agent_and_opponent_events(self) -> None:
        opponent = RecordingOpponent()
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2, opponent=opponent, ticks_per_step=3)
        env.reset()
        env.step(actions(WALK_RIGHT, 2))
        assert opponent.calls == [
            (2, ["opponent-0", "opponent-1"], [START_SIM_TIME_MS] * 2)
        ]
        assert opponent.resets == [[0, 1]]
        step = server.step_requests()[-1]
        assert step["ticksPerStep"] == 3
        room = step["rooms"][0]
        assert room["playerToken"] == "token-0"
        assert room["actions"] == {
            "agent-0": [RIGHT],
            "opponent-0": [LEFT],
        }
        env.close()

    def test_observation_uses_sim_time(self) -> None:
        """The wait feature reads the room's sim time, not a wall clock."""
        server = FakeTrainingServer()
        server.agent_state = {"ready": float(START_SIM_TIME_MS + 400)}
        env = make_env(server, num_envs=1)
        obs = np.asarray(env.reset())
        assert obs[0][WAIT] == pytest.approx(0.4)
        raw, _, _, _ = env.step(idle_actions(1))
        # One 80 ms step later 80 ms of the wait are over.
        assert np.asarray(raw)[0][WAIT] == pytest.approx(0.32)
        env.close()

    def test_controls_are_mapped_at_sim_time(self) -> None:
        """A hop is sent once the room's sim time reaches the player's ready time."""
        server = FakeTrainingServer()
        # The first step is sent at the start time, the second one step later.
        server.agent_state = {"ready": float(START_SIM_TIME_MS + 80)}
        env = make_env(server, num_envs=1)
        env.reset()
        sent = []
        for _ in range(2):
            obs, _, _, _ = env.step(actions(HOP))
            sent.append(agent_events(server.step_requests()[-1], 0, env.agent_id(0)))
            # The observation has what was chosen, sent or not.
            assert np.asarray(obs)[0][HOPPED] == 1.0
        assert sent == [[], [HOPS]]
        env.close()

    @pytest.mark.parametrize(
        ("kwargs", "match"),
        [
            ({"ticks_per_step": 0}, "ticks_per_step"),
            ({"ticks_per_step": 51}, "ticks_per_step"),
            ({"num_envs": 0}, "num_envs"),
            ({"seed": -1}, "seed"),
            ({"setup_retries": 0}, "setup_retries"),
        ],
    )
    def test_rejects_bad_arguments(self, kwargs: dict[str, int], match: str) -> None:
        with pytest.raises(ValueError, match=match):
            make_env(FakeTrainingServer(), **kwargs)

    def test_accepts_the_largest_step(self) -> None:
        env = make_env(FakeTrainingServer(), num_envs=1, ticks_per_step=50)
        env.reset()
        env.step(idle_actions(1))
        assert env.sim_time_ms(0) == START_SIM_TIME_MS + 50 * 20
        env.close()

    def test_rejects_wrong_action_shape(self) -> None:
        env = make_env(FakeTrainingServer(), num_envs=2)
        env.reset()
        with pytest.raises(ValueError, match="shape"):
            env.step(idle_actions(3))
        env.close()

    def test_rejects_opponent_batch_of_wrong_length(self) -> None:
        class ShortOpponent(RecordingOpponent):
            def __call__(
                self,
                states: Sequence[ToyState],
                player_ids: Sequence[str],
                sim_times_ms: Sequence[int],
            ) -> list[list[str]]:
                return []

        env = make_env(FakeTrainingServer(), num_envs=2, opponent=ShortOpponent())
        env.reset()
        with pytest.raises(ValueError, match="Opponent returned 0 event lists"):
            env.step(idle_actions(2))
        env.close()

    def test_seed_changes_later_room_seeds(self) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2)
        env.reset()
        assert list(env.seed(9)) == [9, 10]
        env.reset()
        assert [e["seed"] for e in server.step_requests()[-1]["rooms"]] == [
            derive_seed(9, i, 1) for i in range(2)
        ]
        with pytest.raises(ValueError, match="seed must be non-negative, got -1"):
            env.seed(-1)
        env.close()

    def test_vec_env_accessors_cover_the_chosen_envs(self) -> None:
        """What SB3's wrappers use: the whole env's attributes and methods, one answer
        per env asked for, and no per-env wrapper."""
        env = make_env(FakeTrainingServer(), num_envs=2)
        env.set_attr("render_mode", "none")
        assert env.get_attr("render_mode") == ["none", "none"]
        assert env.env_method("get_attr", "num_envs", indices=[1]) == [[2, 2]]
        assert env.env_is_wrapped(VecEnv) == [False, False]
        env.close()

    def test_step_wait_without_step_async_raises(self) -> None:
        env = make_env(FakeTrainingServer(), num_envs=1)
        env.reset()
        with pytest.raises(RuntimeError, match="step_async"):
            env.step_wait()
        env.close()

    def test_close_closes_the_client(self) -> None:
        env = make_env(FakeTrainingServer(), num_envs=1)
        env.reset()
        env.close()
        with pytest.raises(RuntimeError, match="client has been closed"):
            env.reset()

    def test_close_closes_its_rooms_once(self) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=3)
        env.reset()
        env.close()
        assert [room.closed for room in server.rooms] == [True] * 3
        requests = len(server.requests)
        env.close()
        assert len(server.requests) == requests

    def test_close_closes_rooms_of_a_failed_setup(self) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2, setup_retries=1)
        create_room = env._create_room

        def fail_second_join(env_index: int) -> object:
            if env_index == 1:
                server.setup_error = "boom"
            return create_room(env_index)

        env._create_room = fail_second_join  # ty: ignore[invalid-assignment]
        with pytest.raises(SteppedEnvError, match="boom"):
            env.reset()
        env.close()
        assert [room.closed for room in server.rooms] == [True]

    @pytest.mark.parametrize("failure", ["transport", "status"])
    def test_close_survives_a_failed_request(self, failure: str) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=1)
        env.reset()
        if failure == "transport":
            server.fail_step_transport = True
        else:
            server.step_status = 500
        env.close()
        with pytest.raises(RuntimeError, match="client has been closed"):
            env.reset()

    def test_step_before_reset_raises(self) -> None:
        env = make_env(FakeTrainingServer())
        with pytest.raises(RuntimeError, match="reset"):
            env.step(idle_actions())
        env.close()


def agent_events(body: dict[str, Any], room: int, agent_id: str) -> list[Any]:
    """The agent's events in one room's entry of a step request."""
    return body["rooms"][room].get("actions", {}).get(agent_id, [])


def scripted_run_digest(env_class: type, **kwargs: Any) -> str:
    """A hash of every step request, reward, done and info of a scripted run.

    Two rooms on random states play seeded random actions and the agent's held
    controls; deaths and kills end some one-life episodes and the time limit the
    rest. The episodes' wall time (`t`) is left out.
    """
    server = FakeTrainingServer(seed=3)
    server.random_states = True
    env = env_class(
        num_envs=2,
        http_url="http://fake",
        transport=server.transport,
        seed=5,
        reward_config=REWARDS,
        termination_config=ToyEnd(max_steps=6),
        opponent=RecordingOpponent(),
        game=ToyGame(),
        # The default map of that commit, which the infos name
        map_type="default",
        **kwargs,
    )
    rng = np.random.default_rng(11)
    record: list[Any] = [np.round(np.asarray(env.reset()), 6).tolist()]
    for step in range(14):
        if step % 5 == 2:
            server.kill_agent(step % 2)
        if step % 7 == 3:
            server.kill_opponent(1)
        chosen = (
            held_actions(2)
            if step % 3 == 0
            else np.stack([rng.integers(0, dims, size=2) for dims in ACTION_DIMS], 1)
        )
        obs, rewards, dones, infos = env.step(chosen)
        for info in infos:
            if "episode" in info:
                info["episode"].pop("t")
                info["terminal_observation"] = np.round(
                    info["terminal_observation"], 6
                ).tolist()
        record.append(
            [
                np.round(np.asarray(obs), 6).tolist(),
                np.round(rewards.astype(float), 6).tolist(),
                dones.tolist(),
                infos,
            ]
        )
    env.close()
    record.append(server.step_requests())
    return hashlib.sha256(json.dumps(record, sort_keys=True).encode()).hexdigest()


ONE_DECISION_STEP_DIGEST = (
    "a7119e7847f3c26143854489639f78023cd01985ba308c97046eda74b6b83c90"
)
"""`scripted_run_digest` of the environment of commit f61037a, which still had teams."""


class TestSteppedVecEnvDecisionSteps:
    """One env step is one decision of the agent, spanning decision_steps server
    steps."""

    def test_decision_spans_server_steps(self) -> None:
        """AC1.1: three requests per env step, the agent's events in the first only,
        and each room's sim time up by three server steps."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2, ticks_per_step=4, decision_steps=3)
        env.reset()
        for _ in range(2):
            before = len(server.step_requests())
            sim_times = [env.sim_time_ms(i) for i in range(2)]
            env.step(held_actions(2))
            requests = server.step_requests()[before:]
            assert len(requests) == 3
            assert all(body["ticksPerStep"] == 4 for body in requests)
            for room in range(2):
                agent_id = env.agent_id(room)
                assert agent_events(requests[0], room, agent_id)
                assert agent_events(requests[1], room, agent_id) == []
                assert agent_events(requests[2], room, agent_id) == []
                assert env.sim_time_ms(room) == sim_times[room] + 3 * 4 * 20
        env.close()

    def test_opponent_decides_every_server_step(self) -> None:
        """AC1.2: the opponent is called on each server step, and its events are in
        each request."""
        server = FakeTrainingServer()
        opponent = RecordingOpponent()
        env = make_env(server, num_envs=2, decision_steps=3, opponent=opponent)
        env.reset()
        before = len(server.step_requests())
        env.step(idle_actions(2))
        requests = server.step_requests()[before:]
        assert len(opponent.calls) == 3
        # Each call sees the sim time of its own server step.
        start = opponent.calls[0][2]
        assert [call[2] for call in opponent.calls] == [
            [t + k * 80 for t in start] for k in range(3)
        ]
        for body in requests:
            for room in range(2):
                events = body["rooms"][room]["actions"][env.opponent_id(room)]
                assert events == [LEFT]
        env.close()

    def test_reward_sums_server_steps(self) -> None:
        """AC1.3: the env step's reward is the sum of its server steps' rewards,
        timestep penalties included."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            decision_steps=3,
            reward_config=REWARDS,
            termination_config=GOES_ON,
        )
        env.reset()
        first = len(server.step_requests()) + 1
        server.before_step[first + 1] = lambda: server.kill_agent(0)
        server.before_step[first + 2] = lambda: server.kill_opponent(0)
        _, rewards, dones, _ = env.step(idle_actions(2))
        assert not dones.any()
        assert rewards[0] == pytest.approx(
            REWARDS.death + REWARDS.kill + 3 * REWARDS.step
        )
        assert rewards[1] == pytest.approx(3 * REWARDS.step)
        env.close()

    @pytest.mark.parametrize("end_on", [1, 2, 3])
    def test_episode_ending_inside_decision(self, end_on: int) -> None:
        """AC1.4: a room whose episode ends on a server step of a decision takes
        the rest without the agent's events, reports that step's terminal
        observation and reward, and returns its new episode's first observation.
        The issue's case is the second of three."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            decision_steps=3,
            reward_config=REWARDS,
            termination_config=ToyEnd(),
        )
        env.reset()
        builder = ToyObserver()
        action = held_actions(2)
        chosen = ToyGame().controls_from_action(action[1])
        first = len(server.step_requests()) + 1
        server.before_step[first + end_on - 1] = lambda: server.kill_agent(1)
        expected_terminal: list[np.ndarray] = []
        sim_at_end: list[int] = []

        def after_the_ending_step() -> None:
            # The ending server step's result is in: the room's terminal state.
            sim_at_end.append(env.sim_time_ms(1))
            expected_terminal.append(
                builder.build(
                    env.game_state(1),
                    env.agent_id(1),
                    now_ms=env.sim_time_ms(1),
                    previous_controls=chosen,
                )
            )

        # The next request: a later server step, or the reset after the third.
        server.before_step[first + end_on] = after_the_ending_step
        start_sim = env.sim_time_ms(1)
        obs, rewards, dones, infos = env.step(action)

        requests = server.step_requests()[first - 1 :]
        # Three server steps of both rooms, then the reset of room 1 alone.
        assert len(requests) == 4
        assert agent_events(requests[0], 1, env.agent_id(1))
        for body in requests[1:3]:
            assert [e["roomId"] for e in body["rooms"]] == ["room-0", "room-1"]
            assert agent_events(body, 1, env.agent_id(1)) == []
        assert [e["roomId"] for e in requests[3]["rooms"]] == ["room-1"]
        assert requests[3]["rooms"][0]["reset"] is True

        assert dones.tolist() == [False, True]
        assert sim_at_end == [start_sim + end_on * 80]
        assert rewards[1] == pytest.approx(REWARDS.death + end_on * REWARDS.step)
        assert infos[1]["episode"]["l"] == end_on
        assert infos[1]["episode"]["deaths"] == 1
        np.testing.assert_array_equal(
            infos[1]["terminal_observation"], expected_terminal[0]
        )
        new_first = builder.build(
            env.game_state(1),
            env.agent_id(1),
            now_ms=env.sim_time_ms(1),
            previous_controls=ToyControls(),
        )
        np.testing.assert_array_equal(np.asarray(obs)[1], new_first)
        # A reset neither advances nor rewinds the clock: the room's clock kept
        # pace with the third server step.
        assert env.sim_time_ms(1) == start_sim + 3 * 80
        assert rewards[0] == pytest.approx(3 * REWARDS.step)
        env.close()

    def test_rooms_ending_on_different_server_steps(self) -> None:
        """Two rooms whose episodes end on the first and the third server step of
        one decision each report their own step, and are reset together."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            decision_steps=3,
            reward_config=REWARDS,
            termination_config=ToyEnd(),
        )
        env.reset()
        first = len(server.step_requests()) + 1
        server.before_step[first] = lambda: server.kill_agent(0)
        server.before_step[first + 2] = lambda: server.kill_agent(1)
        _, rewards, dones, infos = env.step(idle_actions(2))
        assert dones.tolist() == [True, True]
        assert [info["episode"]["l"] for info in infos] == [1, 3]
        assert rewards.tolist() == pytest.approx(
            [
                REWARDS.death + REWARDS.step,
                REWARDS.death + 3 * REWARDS.step,
            ]
        )
        reset = server.step_requests()[-1]
        assert [e["roomId"] for e in reset["rooms"]] == ["room-0", "room-1"]
        assert all(e["reset"] for e in reset["rooms"])
        env.close()

    def test_time_limit_inside_decision(self) -> None:
        """An episode cut off by the time limit on a decision's first server step
        is truncated there: the limit counts server steps, not decisions."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=1,
            decision_steps=3,
            reward_config=REWARDS,
            termination_config=ToyEnd(max_steps=4),
        )
        env.reset()
        _, _, dones, _ = env.step(held_actions(1))
        assert not dones[0]
        before = len(server.step_requests())
        _, rewards, dones, infos = env.step(held_actions(1))
        requests = server.step_requests()[before:]
        assert dones[0]
        assert infos[0]["TimeLimit.truncated"] is True
        assert infos[0]["episode"]["l"] == 4
        assert rewards[0] == pytest.approx(REWARDS.step)
        # The decision's other two server steps carry no agent events, then the
        # room is reset.
        assert len(requests) == 4
        assert agent_events(requests[0], 0, env.agent_id(0))
        assert agent_events(requests[1], 0, env.agent_id(0)) == []
        assert agent_events(requests[2], 0, env.agent_id(0)) == []
        assert requests[3]["rooms"][0]["reset"] is True
        env.close()

    def test_no_mapping_between_decisions(self) -> None:
        """AC1.5: a learner stopped by a wall on a decision's first server step
        sends no move key on the second and third."""
        server = FakeTrainingServer()
        server.agent_state = {"held": True}
        env = make_env(server, num_envs=1, decision_steps=3)
        env.reset()
        for _ in range(2):
            before = len(server.step_requests())
            env.step(actions(WALK_RIGHT))
            requests = server.step_requests()[before:]
            agent_id = env.agent_id(0)
            assert agent_events(requests[0], 0, agent_id) == [RIGHT]
            assert agent_events(requests[1], 0, agent_id) == []
            assert agent_events(requests[2], 0, agent_id) == []
        env.close()

    def test_one_decision_step_is_unchanged(self) -> None:
        """The requests, observations, rewards and infos are those of the environment
        before it lost its teams, for the same seed and actions."""
        assert scripted_run_digest(SteppedVecEnv) == ONE_DECISION_STEP_DIGEST
        assert (
            scripted_run_digest(SteppedVecEnv, decision_steps=1)
            == ONE_DECISION_STEP_DIGEST
        )

    @pytest.mark.parametrize(
        ("ticks_per_step", "decision_steps"), [(4, 0), (4, 13), (50, 2), (10, 6)]
    )
    def test_decision_steps_out_of_range(
        self, ticks_per_step: int, decision_steps: int
    ) -> None:
        """No decision steps, or a decision past 50 ticks (1 s), is refused."""
        with pytest.raises(ValueError, match="decision_steps"):
            make_env(
                FakeTrainingServer(),
                ticks_per_step=ticks_per_step,
                decision_steps=decision_steps,
            )

    @pytest.mark.parametrize(
        ("ticks_per_step", "decision_steps"), [(4, 1), (4, 12), (10, 5), (50, 1)]
    )
    def test_decision_steps_in_range(
        self, ticks_per_step: int, decision_steps: int
    ) -> None:
        """Every decision up to exactly 50 ticks is accepted."""
        env = make_env(
            FakeTrainingServer(),
            ticks_per_step=ticks_per_step,
            decision_steps=decision_steps,
        )
        assert env.decision_steps == decision_steps
        env.close()


class TestSteppedVecEnvSetupAndResponses:
    """Setup retries only unsent requests; malformed step responses and players
    the env did not join stop the run."""

    @pytest.fixture(autouse=True)
    def _no_backoff(self, monkeypatch: pytest.MonkeyPatch) -> None:
        monkeypatch.setattr("bot.gym.stepped_env.time.sleep", lambda _: None)

    @staticmethod
    def setup_requests(server: FakeTrainingServer, endpoint: str) -> int:
        return sum(1 for path, _ in server.requests if path == endpoint)

    @pytest.mark.parametrize("endpoint", ["/api/createGame", "/api/joinGame"])
    def test_setup_retries_a_transient_transport_error(self, endpoint: str) -> None:
        """AC1.1: a connection refused once is retried, and each room holds one
        agent and one opponent."""
        server = FakeTrainingServer()
        server.fail_setup_transport = 1
        server.fail_setup_endpoint = endpoint
        env = make_env(server, num_envs=2)
        env.reset()
        # The failed attempt, its retry, and the second room's request
        assert self.setup_requests(server, endpoint) == 3
        assert len(server.rooms) == 2
        for i, room in enumerate(server.rooms):
            assert room.opponent_id
            assert room.extra_opponent_ids == []
            assert set(env.game_state(i).players) == {room.agent_id, room.opponent_id}
        env.close()

    @pytest.mark.parametrize(
        ("error", "retried"),
        [
            (httpx.ConnectError, True),
            (httpx.ConnectTimeout, True),
            (httpx.PoolTimeout, True),
            (httpx.ReadTimeout, False),
            (httpx.WriteTimeout, False),
            (httpx.ReadError, False),
            (httpx.RemoteProtocolError, False),
        ],
    )
    def test_setup_retries_only_a_request_that_was_never_sent(
        self, error: type[httpx.TransportError], retried: bool
    ) -> None:
        server = FakeTrainingServer()
        server.fail_setup_transport = 1
        server.setup_transport_error = error
        server.fail_setup_endpoint = "/api/joinGame"
        env = make_env(server, num_envs=1)
        if retried:
            env.reset()
            assert self.setup_requests(server, "/api/joinGame") == 2
        else:
            with pytest.raises(
                SteppedEnvError, match=f"/api/joinGame.*{error.__name__}"
            ):
                env.reset()
            assert self.setup_requests(server, "/api/joinGame") == 1
        env.close()

    def test_setup_does_not_retry_a_handled_join(self) -> None:
        """AC1.2: a join whose answer is lost is not sent again, so the room holds
        no opponent the env does not know of."""
        server = FakeTrainingServer()
        server.lose_setup_answer = "/api/joinGame"
        env = make_env(server, num_envs=1)
        with pytest.raises(SteppedEnvError, match="may have handled the request"):
            env.reset()
        assert self.setup_requests(server, "/api/joinGame") == 1
        assert server.rooms[0].extra_opponent_ids == []
        env.close()
        assert server.rooms[0].closed

    def test_setup_does_not_retry_a_handled_create(self) -> None:
        """AC1.3: a create whose answer is lost is not sent again, and close()
        sends nothing for the room the env never learned of."""
        server = FakeTrainingServer()
        server.lose_setup_answer = "/api/createGame"
        env = make_env(server, num_envs=2)
        with pytest.raises(SteppedEnvError, match="ReadTimeout"):
            env.reset()
        assert [path for path, _ in server.requests] == ["/api/createGame"]
        assert len(server.rooms) == 1
        env.close()
        assert server.step_requests() == []
        assert not server.rooms[0].closed

    def test_setup_gives_up_after_its_retries(self) -> None:
        """AC1.4: setup_retries unsent failures in a row raise SteppedEnvError and
        leave no room."""
        server = FakeTrainingServer()
        server.fail_setup_transport = 3
        env = make_env(server, num_envs=1, setup_retries=3)
        with pytest.raises(SteppedEnvError, match="failed after 3 attempts"):
            env.reset()
        assert server.rooms == []
        env.close()

    def test_setup_error_response_raises_with_status(self) -> None:
        server = FakeTrainingServer()
        server.setup_error = "map not found"
        env = make_env(server, num_envs=1)
        with pytest.raises(SteppedEnvError, match="HTTP 500: map not found"):
            env.reset()
        assert [p for p, _ in server.requests] == ["/api/createGame"]
        env.close()

    @pytest.mark.parametrize(
        ("malform", "match"),
        [
            ("non_json", "not JSON"),
            ("drop_room", "holds 1 rooms, expected 2"),
            ("no_sim_time", "no simTimeMs"),
            ("no_opponent", "no state for its opponent"),
            # AC2.1 and AC2.3: a player the env did not join, with a state and
            # stats, or with stats alone
            ("extra_player", "room-0 reported player ghost-player"),
            ("extra_player_stats", "room-0 reported player ghost-player"),
        ],
    )
    def test_malformed_step_response_raises(self, malform: str, match: str) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2)
        env.reset()
        server.malform_next_step = malform
        with pytest.raises(SteppedEnvError, match=match):
            env.step(idle_actions(2))
        env.close()

    @pytest.mark.parametrize("malform", ["extra_player", "extra_player_stats"])
    def test_unknown_player_in_a_reset_result_raises(self, malform: str) -> None:
        """AC2.1: the reset that ends an episode checks its result too."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2)
        env.reset()
        server.malform_next_step = malform
        with pytest.raises(
            SteppedEnvError, match="room-0 reported player ghost-player"
        ):
            env.reset()
        env.close()

    def test_unknown_player_at_reset_raises(self) -> None:
        """AC2.2: a room created with a player the env did not join stops the run
        at the first reset, before any episode starts."""
        server = FakeTrainingServer()
        server.ghost_at_creation = True
        opponent = RecordingOpponent()
        env = make_env(server, num_envs=2, opponent=opponent)
        with pytest.raises(SteppedEnvError, match="room-0 reported player ghost-0"):
            env.reset()
        assert opponent.resets == []
        assert len(server.step_requests()) == 1
        env.close()


class TestServerWithOldPlayerStats:
    """A server that lacks a statistic the game needs is refused, not read as 0."""

    def test_reset_raises(self) -> None:
        server = FakeTrainingServer()
        server.malform_next_step = "old_player_stats"
        env = make_env(server, num_envs=2)
        with pytest.raises(SteppedEnvError, match="room-0.*deaths.*predates"):
            env.reset()
        env.close()

    def test_step_raises(self) -> None:
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2)
        env.reset()
        server.malform_next_step = "old_player_stats"
        with pytest.raises(SteppedEnvError, match="room-0.*deaths.*predates"):
            env.step(idle_actions(2))
        env.close()


class TestSteppedVecEnvRewards:
    """Rewards and episode counts come from the step's player stats."""

    def test_kill_reward_and_count(self) -> None:
        server = FakeTrainingServer()
        env = make_env(
            server, num_envs=2, reward_config=REWARDS, termination_config=GOES_ON
        )
        env.reset()
        server.kill_opponent(1)
        _, rewards, _, _ = env.step(idle_actions(2))
        assert rewards[0] == pytest.approx(REWARDS.step)
        assert rewards[1] == pytest.approx(REWARDS.kill + REWARDS.step)
        assert env.episode_stats(1)["episode_kills"] == 1
        assert env.episode_stats(0)["episode_kills"] == 0
        env.close()

    def test_death_penalty(self) -> None:
        server = FakeTrainingServer()
        env = make_env(
            server, num_envs=1, reward_config=REWARDS, termination_config=GOES_ON
        )
        env.reset()
        server.kill_agent(0)
        _, rewards, dones, _ = env.step(idle_actions(1))
        assert rewards[0] == pytest.approx(REWARDS.death + REWARDS.step)
        assert not dones[0]
        assert env.episode_stats(0)["episode_deaths"] == 1
        env.close()

    def test_episode_return_and_the_next_one_from_zero(self) -> None:
        """Stats that carry over a reset (the server zeroes them) pay nothing."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=1, reward_config=REWARDS)
        env.reset()
        env.step(idle_actions(1))
        server.kill_opponent(0)
        _, rewards, dones, infos = env.step(idle_actions(1))
        assert dones[0]
        assert infos[0]["TimeLimit.truncated"] is False
        assert infos[0]["termination_reason"] == "opponents_dead"
        episode = infos[0]["episode"]
        assert (episode["kills"], episode["deaths"], episode["l"]) == (1, 0, 2)
        assert episode["r"] == pytest.approx(REWARDS.kill + 2 * REWARDS.step)

        _, rewards, dones, _ = env.step(idle_actions(1))
        assert rewards[0] == pytest.approx(REWARDS.step)
        assert not dones[0]
        assert env.episode_stats(0)["episode_kills"] == 0
        env.close()

    def test_step_limit_is_a_draw(self) -> None:
        """Reaching the environment's step limit truncates, in SB3's convention."""
        env = make_env(FakeTrainingServer(), num_envs=2, max_episode_steps=5)
        env.reset()
        for _ in range(4):
            _, _, dones, _ = env.step(idle_actions(2))
            assert not dones.any()
        _, _, dones, infos = env.step(idle_actions(2))
        assert dones.tolist() == [True, True]
        for info in infos:
            assert info["TimeLimit.truncated"] is True
            assert info["episode"]["outcome"] == "draw"
            assert info["episode"]["l"] == 5
            assert info["terminal_observation"].shape == env.observation_space.shape
        env.close()

    def test_kill_on_last_step_is_win(self) -> None:
        """A kill on the step that reaches the limit terminates as a win."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2, max_episode_steps=2)
        env.reset()
        env.step(idle_actions(2))
        server.kill_opponent(1)
        _, _, dones, infos = env.step(idle_actions(2))
        assert dones.tolist() == [True, True]
        assert infos[1]["TimeLimit.truncated"] is False
        assert infos[1]["episode"]["outcome"] == "win"
        assert infos[0]["episode"]["outcome"] == "draw"
        env.close()

    def test_death_in_a_step_lets_go_of_the_keys(self) -> None:
        """A player that died and respawned within a step is alive in its state, but
        the server has let go of its keys: the agent's move is sent again."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=1, termination_config=GOES_ON)
        env.reset()
        sent = []
        for step in range(4):
            if step == 1:
                server.kill_agent(0)
            env.step(actions(WALK_RIGHT))
            sent.append(agent_events(server.step_requests()[-1], 0, env.agent_id(0)))
        assert sent == [[RIGHT], [], [RIGHT], []]
        env.close()


class TestFreeForAll:
    """Rooms with several opponents: the last one standing wins."""

    REWARDS = ToyReward(kill=0.5, death=-1.0, step=0.0)

    def make_free_for_all(
        self, server: FakeTrainingServer, num_envs: int = 1, **kwargs: object
    ) -> tuple[SteppedVecEnv, list[RecordingOpponent]]:
        opponents = [RecordingOpponent("left"), RecordingOpponent("right")]
        env = make_env(
            server,
            num_envs,
            opponent=opponents[0],
            extra_opponents=opponents[1:],
            reward_config=self.REWARDS,
            **kwargs,
        )
        env.reset()
        return env, opponents

    @staticmethod
    def step(env: SteppedVecEnv) -> tuple[float, bool, dict]:
        _, rewards, dones, infos = env.step(idle_actions(env.num_envs))
        return float(rewards[0]), bool(dones[0]), infos[0]

    def test_dead_players_stay_dead_only_in_a_free_for_all(self) -> None:
        server = FakeTrainingServer()
        self.make_free_for_all(server)
        make_env(server, 1).reset()

        created = [b for path, b in server.requests if path == "/api/createGame"]
        assert [body.get("disableRespawn") for body in created] == [True, None]

    def test_each_opponent_plays_its_own_player(self) -> None:
        server = FakeTrainingServer()
        env, opponents = self.make_free_for_all(server)
        self.step(env)

        seats = [opponent.calls[0][1][0] for opponent in opponents]
        everyone = {env.agent_id(0), *seats}
        assert everyone == set(server.rooms[0].kills)
        received = server.rooms[0].received_actions[0]
        assert [received[seat] for seat in seats] == [
            [event] for event in (LEFT, RIGHT)
        ]
        assert [opponent.resets for opponent in opponents] == [[[0]], [[0]]]

    def test_wins_when_every_opponent_is_dead(self) -> None:
        server = FakeTrainingServer()
        env, opponents = self.make_free_for_all(server)
        self.step(env)
        first, second = (opponent.calls[0][1][0] for opponent in opponents)
        agent = env.agent_id(0)

        server.kill(0, second, first)
        reward, done, _ = self.step(env)
        assert (reward, done) == (0.0, False)

        server.kill(0, agent, second)
        reward, done, info = self.step(env)
        assert (reward, done) == (0.5, True)
        assert info["episode"]["outcome"] == "win"
        assert info["episode"]["kills"] == 1

    def test_wins_when_the_opponents_kill_each_other(self) -> None:
        """Outliving them is enough."""
        server = FakeTrainingServer()
        env, opponents = self.make_free_for_all(server)
        self.step(env)
        first, second = (opponent.calls[0][1][0] for opponent in opponents)

        server.kill(0, first, second)
        server.kill(0, second, first)
        reward, done, info = self.step(env)
        assert (reward, done) == (0.0, True)
        episode = info["episode"]
        assert (episode["outcome"], episode["kills"]) == ("win", 0)

    def test_dying_is_a_loss_whatever_the_kills(self) -> None:
        server = FakeTrainingServer()
        env, opponents = self.make_free_for_all(server)
        self.step(env)
        first, second = (opponent.calls[0][1][0] for opponent in opponents)
        agent = env.agent_id(0)

        server.kill(0, agent, first)
        server.kill(0, agent, second)
        server.kill(0, second, agent)
        reward, done, info = self.step(env)
        assert (reward, done) == (0.0, True)
        assert info["episode"]["outcome"] == "loss"

    def test_step_limit_is_a_draw(self) -> None:
        server = FakeTrainingServer()
        env, opponents = self.make_free_for_all(server, max_episode_steps=2)
        self.step(env)
        server.kill(0, env.agent_id(0), opponents[0].calls[0][1][0])
        _, done, info = self.step(env)
        assert done
        assert info["episode"]["outcome"] == "draw"

    def test_agent_takes_every_seat(self) -> None:
        """An agent that always joined first would have the best spawns."""
        server = FakeTrainingServer()
        env, _ = self.make_free_for_all(server, 60)
        seats = [
            list(room.kills).index(env.agent_id(i))
            for i, room in enumerate(server.rooms)
        ]
        assert min(seats.count(seat) for seat in range(3)) >= 10

    def test_seat_changes_between_episodes_and_is_scored(self) -> None:
        """Each episode is scored for the player the agent is in it."""
        server = FakeTrainingServer()
        env, _ = self.make_free_for_all(server)
        players = list(server.rooms[0].kills)
        seats = set()
        for episode in range(12):
            agent = env.agent_id(0)
            seats.add(agent)
            others = [player for player in players if player != agent]
            if episode % 2:
                server.kill(0, others[0], agent)
                expected = (-1.0, "loss", 0, 1)
            else:
                for other in others:
                    server.kill(0, agent, other)
                expected = (1.0, "win", 2, 0)
            reward, done, info = self.step(env)
            assert done
            result = info["episode"]
            assert (
                reward,
                result["outcome"],
                result["kills"],
                result["deaths"],
            ) == expected
        assert seats == set(players)

    def test_seed_fixes_the_seats_whatever_the_player_ids(self) -> None:
        """The server makes the IDs at random, and places players as they joined."""

        def seats(seed: int) -> list[list[int]]:
            server = FakeTrainingServer()
            server.random_player_ids = True
            env, opponents = self.make_free_for_all(server, 20, seed=seed)
            self.step(env)
            return [
                [
                    list(room.kills).index(player)
                    for player in (
                        env.agent_id(i),
                        *(opponent.calls[0][1][i] for opponent in opponents),
                    )
                ]
                for i, room in enumerate(server.rooms)
            ]

        assert seats(3) == seats(3) != seats(4)

    def test_players_are_listed_in_join_order(self) -> None:
        """Their order breaks ties in observations, so it must not be the IDs'."""
        server = FakeTrainingServer()
        server.random_player_ids = True
        env, _ = self.make_free_for_all(server, 20)
        for i, room in enumerate(server.rooms):
            assert list(env.game_state(i).players) == list(room.kills)

    def test_server_that_would_respawn_the_dead_is_refused(self) -> None:
        server = FakeTrainingServer()
        server.ignores_disable_respawn = True
        env = make_env(server, 1, extra_opponents=[RecordingOpponent()])
        with pytest.raises(SteppedEnvError, match="disableRespawn"):
            env.reset()
        # The room exists by then, and is not left on the server.
        env.close()
        assert server.rooms[0].closed


class TestHelpers:
    """Seed derivation and the coalescing stream."""

    def test_derive_seed_is_deterministic_and_distinct(self) -> None:
        assert derive_seed(5, 0, 0) == derive_seed(5, 0, 0)
        seeds = {
            derive_seed(5, env, episode) for env in range(4) for episode in range(4)
        }
        assert len(seeds) == 16
        assert derive_seed(5, 0, 0) != derive_seed(6, 0, 0)

    def test_coalescing_stream_sends_writes_together(self) -> None:
        class RecordingStream(httpcore.NetworkStream):
            def __init__(self) -> None:
                self.writes: list[bytes] = []

            def write(self, buffer: bytes, timeout: float | None = None) -> None:
                self.writes.append(buffer)

            def read(self, max_bytes: int, timeout: float | None = None) -> bytes:
                return b"response"

        inner = RecordingStream()
        stream = _CoalescingStream(inner)
        stream.write(b"headers")
        stream.write(b"body")
        assert inner.writes == []
        assert stream.read(100) == b"response"
        assert inner.writes == [b"headersbody"]
        stream.read(100)
        assert inner.writes == [b"headersbody"]


def create_requests(server: FakeTrainingServer) -> list[dict[str, Any]]:
    return [body for path, body in server.requests if path == "/api/createGame"]


class TestSteppedVecEnvRoomSettings:
    """Rooms are created with the run's room settings (#423, scenario 1)."""

    def test_settings_reach_create_requests(self) -> None:
        """AC1.1: the settings' maps reach every create request, its 16 rooms spread
        8 per map."""
        settings = RoomSettings(map_types=["vale", "arena"])
        server = FakeTrainingServer()
        env = make_env(server, num_envs=16, room_settings=settings)
        env.reset()
        requests = create_requests(server)
        assert len(requests) == 16
        maps = [body["mapType"] for body in requests]
        assert maps == ["vale", "arena"] * 8
        # A room keeps its map: later episodes create nothing.
        env.step(idle_actions(16))
        assert len(create_requests(server)) == 16
        env.close()

    def test_defaults_unchanged(self) -> None:
        """AC1.6: a config without any new field creates the same requests as
        before: the default map and none of the new fields."""
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            room_settings=OrchestratorConfig().game_config.room_settings,
        )
        env.reset()
        for body in create_requests(server):
            assert set(body) == {
                "playerName",
                "roomName",
                "mapType",
                "trainingMode",
                "disableRespawnTimer",
                "stepped",
                "seed",
            }
            assert body["mapType"] == "arena"
        env.close()

        for options in ({}, {"map_type": "quarry"}):
            server = FakeTrainingServer()
            env = make_env(server, num_envs=2, **options)
            env.reset()
            assert [body["mapType"] for body in create_requests(server)] == [
                options.get("map_type", "arena")
            ] * 2
            env.close()

    def test_map_type_and_room_settings_refused_together(self) -> None:
        with pytest.raises(ValueError, match="map_type or room_settings"):
            make_env(
                FakeTrainingServer(),
                map_type="quarry",
                room_settings=RoomSettings(map_type="vale"),
            )


class TestSteppedVecEnvState:
    """What the step results' new fields put in each player's view (#423)."""

    def test_map_is_kept(self) -> None:
        """The objects of the map, which only a reset reports, stay for the episode."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=1)
        env.reset()
        trees = env.game_state(0).trees
        assert set(trees) == {f"tree-{i}" for i in range(20)}
        for _ in range(3):
            env.step(idle_actions(1))
            assert env.game_state(0).trees == trees
        env.close()


def requests_since(server: FakeTrainingServer, start: int) -> list[tuple[str, Any]]:
    return server.requests[start:]


def one_life_scenario_env(
    server: FakeTrainingServer,
    num_envs: int,
    scenarios: ScenarioSpec,
    **kwargs: object,
) -> SteppedVecEnv:
    options: dict[str, object] = {
        "termination_config": ToyEnd(max_steps=100),
        "scenarios": scenarios,
        **kwargs,
    }
    return make_env(server, num_envs=num_envs, **options)


def kill_agent_of(server: FakeTrainingServer, env: SteppedVecEnv, i: int) -> None:
    """Script the death of env i's agent, in whichever server room it plays."""
    server.kill_agent(server.room_index(env._rooms[i].room_id))


class TestSteppedVecEnvScenarios:
    """Rooms draw their scenarios from a deck (#425, scenario 1)."""

    def test_room_recreated_after_scenario_episodes(self) -> None:
        """AC1.3: with scenario_episodes 2, room 0's third episode is played in a
        new room created with the next card, after the old room is closed; the
        other rooms send only their steps, and the new room's seeds continue the
        env's episode count."""
        server = FakeTrainingServer()
        spec = ScenarioSpec()
        env = one_life_scenario_env(server, 3, spec, scenario_episodes=2)
        cards = ScenarioDeck(build_scenarios(spec, MAPS), seed=0)
        expected = [cards.deal() for _ in range(4)]

        env.reset()
        assert server.requests[0][0] == "/api/maps"
        creates = create_requests(server)
        for card, body in zip(expected[:3], creates, strict=True):
            assert body["mapType"] == card.map_type
        old_room = env._rooms[0]
        assert old_room.scenario == expected[0]

        kill_agent_of(server, env, 0)
        _, _, dones, _ = env.step(idle_actions(3))
        assert dones.tolist() == [True, False, False]
        assert env._rooms[0] is old_room
        assert len(create_requests(server)) == 3

        start = len(server.requests)
        kill_agent_of(server, env, 0)
        _, _, dones, infos = env.step(idle_actions(3))
        assert dones.tolist() == [True, False, False]
        assert infos[0]["episode"]["scenario"] == expected[0].as_info()
        new_room = env._rooms[0]
        assert new_room is not old_room
        assert new_room.scenario == expected[3]

        paths = [path for path, _ in requests_since(server, start)]
        assert paths == [
            "/api/training/step",
            "/api/training/step",
            "/api/createGame",
            "/api/joinGame",
            "/api/training/step",
        ]
        (_, step), (_, close), (_, create), (_, join), (_, reset) = requests_since(
            server, start
        )
        # The step: every room steps, and nothing else.
        assert [e["roomId"] for e in step["rooms"]] == [
            r.room_id for r in (old_room, *env._rooms[1:])
        ]
        assert not any({"reset", "close", "seed"} & e.keys() for e in step["rooms"])
        # The close: the old room only.
        assert close["rooms"] == [
            {
                "roomId": old_room.room_id,
                "playerToken": old_room.agent_token,
                "close": True,
            }
        ]
        assert server.rooms[server.room_index(old_room.room_id)].closed
        # The create: the next card's map, and the episode count's seed.
        assert create["mapType"] == expected[3].map_type
        assert create["seed"] == derive_seed(0, 0, 2)
        assert join["roomCode"] == new_room.room_code
        # The reset: the new room only, with the third episode's seed.
        assert reset["rooms"] == [
            {
                "roomId": new_room.room_id,
                "playerToken": new_room.agent_token,
                "reset": True,
                "seed": derive_seed(0, 0, 2),
            }
        ]
        # The opponents play the new room's players.
        assert env.opponent_id(0) == new_room.opponent_ids[0]
        assert env.opponent_id(0) in env.game_state(0).players
        env.step(idle_actions(3))
        assert server.step_requests()[-1]["rooms"][0]["roomId"] == new_room.room_id
        env.close()
        # close() closes the rooms in play, not the one closed before.
        assert [r.closed for r in server.rooms] == [True] * 4

    def test_episode_info_holds_the_scenario(self) -> None:
        """AC1.4: an episode's info holds the scenario it was played in."""
        server = FakeTrainingServer()
        spec = ScenarioSpec(maps=["arena"])
        env = one_life_scenario_env(server, 1, spec, scenario_episodes=1)
        env.reset()
        server.kill_agent(0)
        _, _, dones, infos = env.step(idle_actions(1))
        assert dones.tolist() == [True]
        # The next episode is in a new room with the same, only scenario.
        assert len(server.rooms) == 2
        assert infos[0]["episode"]["scenario"] == {"map": "arena"}
        env.close()

    def test_no_scenarios_unchanged(self) -> None:
        """AC1.6: an env without scenarios creates the requests it created before
        scenarios: the literal create bodies of its room settings, no maps
        request, one create per room, and no room closed between episodes."""
        maps = ["vale", "arena"]
        server = FakeTrainingServer()
        env = make_env(server, num_envs=2, room_settings=RoomSettings(map_types=maps))
        env.reset()
        for step in range(25):
            if step % 2 == 0:
                server.kill_agent(step % 4 // 2)
            _, _, _, infos = env.step(idle_actions(2))
            for info, map_type in zip(infos, maps, strict=True):
                if "episode" in info:
                    assert info["episode"]["scenario"] == {"map": map_type}
        env.close()
        requests = [
            (path, {k: v for k, v in body.items() if k != "roomName"})
            for path, body in server.requests
        ]
        assert [body for path, body in requests if path == "/api/createGame"] == [
            {
                "playerName": f"MLBot_{i}",
                "mapType": map_type,
                "trainingMode": True,
                "disableRespawnTimer": True,
                "stepped": True,
                "seed": derive_seed(0, i, 0),
            }
            for i, map_type in enumerate(maps)
        ]
        assert "/api/maps" not in [path for path, _ in requests]
        closes = [
            body
            for path, body in requests
            if path == "/api/training/step"
            and any(e.get("close") for e in body["rooms"])
        ]
        assert len(closes) == 1  # close() at the end

    def test_deck_order_derives_from_the_seed(self) -> None:
        """The rooms' cards are the deck's for the run seed, in env order."""
        for seed in (0, 1):
            server = FakeTrainingServer()
            env = one_life_scenario_env(server, 8, ScenarioSpec(), seed=seed)
            env.reset()
            deck = ScenarioDeck(build_scenarios(ScenarioSpec(), MAPS), seed)
            assert [r.scenario for r in env._rooms] == [deck.deal() for _ in range(8)]
            # Rounds of one card per map: 4 rooms on each of the two maps.
            maps = [r.scenario.map_type for r in env._rooms if r.scenario]
            assert sorted(maps) == ["arena"] * 4 + ["vale"] * 4
            env.close()

    def test_failed_close_warns_and_the_run_goes_on(
        self, caplog: pytest.LogCaptureFixture
    ) -> None:
        """A failed close of an old room logs a warning naming it; the new room
        is created and played."""
        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 2, ScenarioSpec(), scenario_episodes=1)
        env.reset()
        old_id = env._rooms[1].room_id
        server.kill_agent(1)
        server.before_step[3] = lambda: setattr(server, "step_status", 500)
        with caplog.at_level("WARNING"):
            _, _, dones, _ = env.step(idle_actions(2))
        assert dones.tolist() == [False, True]
        assert f"Could not close stepped room {old_id}" in caplog.text
        assert env._rooms[1].room_id != old_id
        env.step(idle_actions(2))
        env.close()

    def test_failed_create_stops_the_run(self) -> None:
        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 2, ScenarioSpec(), scenario_episodes=1)
        env.reset()
        old, kept = env._rooms
        start = len(server.requests)
        server.kill_agent(0)
        server.setup_error = "no more rooms"
        with pytest.raises(SteppedEnvError, match="no more rooms"):
            env.step(idle_actions(2))
        # The old room was closed before the create failed, and nothing else.
        closes = [
            body["rooms"]
            for path, body in requests_since(server, start)
            if path == "/api/training/step"
            and any(e.get("close") for e in body["rooms"])
        ]
        assert closes == [
            [{"roomId": old.room_id, "playerToken": old.agent_token, "close": True}]
        ]
        assert [r.closed for r in server.rooms] == [True, False]
        # close() closes only the room still held, not the one closed already.
        start = len(server.requests)
        env.close()
        (_, body), *rest = requests_since(server, start)
        assert rest == []
        assert [e["roomId"] for e in body["rooms"]] == [kept.room_id]
        assert [r.closed for r in server.rooms] == [True, True]

    def test_room_recreated_every_scenario_episodes(self) -> None:
        """With scenario_episodes 2, a room takes a new card before its episodes
        2 and 4, each new room's seeds continuing the env's episode count."""
        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 2, ScenarioSpec(), scenario_episodes=2)
        cards = ScenarioDeck(build_scenarios(ScenarioSpec(), MAPS), seed=0)
        expected = [cards.deal() for _ in range(4)]
        env.reset()
        rooms = [env._rooms[0]]
        for episode in range(1, 6):
            kill_agent_of(server, env, 0)
            _, _, dones, _ = env.step(idle_actions(2))
            assert dones.tolist() == [True, False]
            if env._rooms[0] is not rooms[-1]:
                rooms.append(env._rooms[0])
                assert episode in (2, 4)
                # Its first reset is the episode's, with that episode's seed.
                assert server.step_requests()[-1]["rooms"] == [
                    {
                        "roomId": rooms[-1].room_id,
                        "playerToken": rooms[-1].agent_token,
                        "reset": True,
                        "seed": derive_seed(0, 0, episode),
                    }
                ]
        assert [r.first_episode for r in rooms] == [0, 2, 4]
        assert [r.scenario for r in rooms] == [expected[0], expected[2], expected[3]]
        creates = [b for b in create_requests(server) if b["playerName"] == "MLBot_0"]
        assert [b["seed"] for b in creates] == [derive_seed(0, 0, e) for e in (0, 2, 4)]
        assert env._rooms[1].first_episode == 0
        env.close()

    def test_rooms_due_together_share_a_close(self) -> None:
        """Rooms due in the same step are closed in one request, created again in
        env order, and only the rooms in play are closed by close()."""
        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 3, ScenarioSpec(), scenario_episodes=1)
        env.reset()
        old = list(env._rooms)
        start = len(server.requests)
        kill_agent_of(server, env, 2)
        kill_agent_of(server, env, 0)
        _, _, dones, _ = env.step(idle_actions(3))
        assert dones.tolist() == [True, False, True]
        requests = requests_since(server, start)
        assert [path for path, _ in requests] == [
            "/api/training/step",
            "/api/training/step",
            "/api/createGame",
            "/api/joinGame",
            "/api/createGame",
            "/api/joinGame",
            "/api/training/step",
        ]
        assert [e["roomId"] for e in requests[1][1]["rooms"]] == [
            old[0].room_id,
            old[2].room_id,
        ]
        assert all(e["close"] for e in requests[1][1]["rooms"])
        assert [requests[2][1]["playerName"], requests[4][1]["playerName"]] == [
            "MLBot_0",
            "MLBot_2",
        ]
        assert env._rooms[1] is old[1]
        assert [e["roomId"] for e in requests[6][1]["rooms"]] == [
            env._rooms[0].room_id,
            env._rooms[2].room_id,
        ]
        start = len(server.requests)
        env.close()
        ((_, body),) = requests_since(server, start)
        assert sorted(e["roomId"] for e in body["rooms"]) == sorted(
            r.room_id for r in env._rooms
        )
        assert all(r.closed for r in server.rooms)

    def test_maps_request_retries_a_transport_error(self) -> None:
        server = FakeTrainingServer()
        server.fail_maps_transport = 1
        env = one_life_scenario_env(server, 1, ScenarioSpec())
        env.reset()
        assert [p for p, _ in server.requests].count("/api/maps") == 2
        assert env._rooms[0].scenario is not None
        env.close()

    def test_maps_request_gives_up_after_its_retries(self) -> None:
        server = FakeTrainingServer()
        server.fail_maps_transport = 2
        env = one_life_scenario_env(server, 1, ScenarioSpec(), setup_retries=2)
        with pytest.raises(SteppedEnvError, match="/api/maps failed after 2 attempts"):
            env.reset()
        assert [p for p, _ in server.requests] == ["/api/maps", "/api/maps"]
        env.close()

    @pytest.mark.parametrize(
        ("status", "body", "match"),
        [
            (503, None, "/api/maps failed with HTTP 503: maps unavailable"),
            (None, {"maps": [{"type": "quarry"}]}, "returned maps that are not valid"),
        ],
    )
    def test_maps_request_error_stops_at_reset(
        self, status: int | None, body: dict[str, Any] | None, match: str
    ) -> None:
        server = FakeTrainingServer()
        server.maps_status = status
        server.maps_body = body
        env = one_life_scenario_env(server, 1, ScenarioSpec())
        with pytest.raises(SteppedEnvError, match=match):
            env.reset()
        assert create_requests(server) == []
        env.close()

    def test_seed_reseeds_the_deck(self) -> None:
        """seed() after the first reset deals later cards in the new seed's
        order, from the deck's start; seed() before it deals every card in the
        new seed's order."""
        scenarios = build_scenarios(ScenarioSpec(), MAPS)

        def cards(seed: int, count: int) -> list[Scenario]:
            deck = ScenarioDeck(scenarios, seed)
            return [deck.deal() for _ in range(count)]

        # The orders differ, so a deck left on seed 0 would fail the test.
        assert cards(0, 4)[1:] != cards(7, 3)

        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 1, ScenarioSpec(), scenario_episodes=1)
        env.reset()
        env.seed(7)
        dealt = []
        for _ in range(3):
            kill_agent_of(server, env, 0)
            env.step(idle_actions(1))
            dealt.append(env._rooms[0].scenario)
        assert dealt == cards(7, 3)
        env.close()

        server = FakeTrainingServer()
        env = one_life_scenario_env(server, 4, ScenarioSpec())
        env.seed(7)
        env.reset()
        assert [r.scenario for r in env._rooms] == cards(7, 4)
        assert cards(0, 4) != cards(7, 4)
        env.close()

    def test_map_the_server_lacks_stops_at_reset(self) -> None:
        server = FakeTrainingServer()
        server.maps = ["vale"]
        env = one_life_scenario_env(server, 1, ScenarioSpec(maps=["arena"]))
        with pytest.raises(SteppedEnvError, match="scenarios.maps: arena not among"):
            env.reset()
        env.close()

    @pytest.mark.parametrize(
        ("kwargs", "match"),
        [
            ({"map_type": "quarry"}, "scenarios or fixed room settings"),
            (
                {"room_settings": RoomSettings(map_types=["quarry"])},
                "scenarios or fixed room settings",
            ),
            ({"scenario_episodes": 0}, "scenario_episodes must be at least 1"),
        ],
    )
    def test_rejects_bad_scenario_arguments(
        self, kwargs: dict[str, object], match: str
    ) -> None:
        with pytest.raises(ValueError, match=match):
            make_env(
                FakeTrainingServer(),
                scenarios=ScenarioSpec(),
                **kwargs,  # ty: ignore[invalid-argument-type]
            )

    def test_fixed_settings_report_their_scenario(self) -> None:
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            room_settings=RoomSettings(map_types=["vale", "quarry"]),
        )
        env.reset()
        assert [r.scenario for r in env._rooms] == [
            Scenario("vale"),
            Scenario("quarry"),
        ]
        env.close()


class TestSteppedVecEnvRoomScenarios:
    """Each room plays a list of scenarios given up front (#426)."""

    @staticmethod
    def scenarios() -> list[Scenario]:
        return [Scenario("arena"), Scenario("vale")]

    def test_rooms_play_their_lists_in_order(self) -> None:
        """Each room is created with its list's first scenario, plays one episode
        per scenario, is created again only when the scenario changes, and keeps
        its last scenario after the list; no deck is built."""
        first, second = self.scenarios()
        server = FakeTrainingServer()
        env = make_env(
            server,
            num_envs=2,
            termination_config=ToyEnd(max_steps=100),
            room_scenarios=[[first, first, second], [second]],
        )
        env.reset()
        assert "/api/maps" not in [path for path, _ in server.requests]
        creates = create_requests(server)
        assert [c["mapType"] for c in creates] == ["arena", "vale"]

        played: list[list[dict[str, Any]]] = [[], []]
        for _ in range(4):
            kill_agent_of(server, env, 0)
            kill_agent_of(server, env, 1)
            _, _, dones, infos = env.step(idle_actions(2))
            assert dones.tolist() == [True, True]
            for i in range(2):
                played[i].append(infos[i]["episode"]["scenario"])
        assert played[0] == [s.as_info() for s in (first, first, second, second)]
        assert played[1] == [second.as_info()] * 4
        # Room 0 was created again once, when its scenario changed; room 1 never.
        assert len(create_requests(server)) == 3
        env.close()

    def test_refuses_lists_that_do_not_fit(self) -> None:
        first, _ = self.scenarios()
        server = FakeTrainingServer()
        with pytest.raises(ValueError, match="room_scenarios"):
            make_env(server, num_envs=2, room_scenarios=[[first]])
        with pytest.raises(ValueError, match="room_scenarios"):
            make_env(server, num_envs=2, room_scenarios=[[first], []])
        with pytest.raises(ValueError, match="not both"):
            make_env(server, num_envs=1, map_type="vale", room_scenarios=[[first]])

    def test_map_types(self) -> None:
        """map_types reads GET /api/maps and creates no room."""
        server = FakeTrainingServer()
        env = make_env(server, num_envs=1)
        assert env.map_types() == list(MAPS)
        assert [path for path, _ in server.requests] == ["/api/maps"]
        env.close()

    def test_map_types_leaves_out_maps_of_other_games(self) -> None:
        """A server can run several games, and the env plays only its own."""
        server = FakeTrainingServer()
        entry = {"name": "Map", "canvas_size_x": 800, "canvas_size_y": 600}
        server.maps_body = {
            "maps": [
                {**entry, "type": "vale", "game": "quest"},
                {**entry, "type": "arena", "game": "toy"},
            ]
        }
        env = make_env(server, num_envs=1)
        assert env.map_types() == ["arena"]
        env.close()
