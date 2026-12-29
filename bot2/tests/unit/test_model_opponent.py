"""Unit tests for registry models as the stepped environment's opponent."""

from pathlib import Path
from typing import Any

import numpy as np
import pytest
import torch
from stable_baselines3 import PPO

from bot.gym.model_opponent import ModelOpponent
from bot.gym.opponents import STATIONARY
from bot.gym.stepped_env import SteppedVecEnv
from bot.training.opponent_pool import FrozenPolicies
from bot.training.registry import ModelRegistry
from tests.unit.fake_training_server import FakeTrainingServer
from tests.unit.registry_models import add_sb3_model, toy_spaces_env
from tests.unit.toy_game import (
    HOPS,
    IDLE,
    LEFT,
    RIGHT,
    STOP,
    TOY,
    WALK_LEFT,
    WALK_RIGHT,
    ToyControls,
    ToyEnd,
    ToyGame,
    ToyObserver,
    ToyState,
    Walker,
    actions,
)

TOY_GAME = ToyGame()


class ScriptedPolicy:
    """Plays scripted actions, the same for every env, and keeps what it saw."""

    def __init__(self, *script: tuple[int, int]) -> None:
        self.script = script
        self.observations: list[np.ndarray] = []
        self.deterministic: list[bool] = []

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, Any]:
        action = self.script[len(self.observations) % len(self.script)]
        self.observations.append(observation.copy())
        self.deterministic.append(deterministic)
        return np.tile(np.array(action), (len(observation), 1)), None


def make_env(
    server: FakeTrainingServer, num_envs: int, opponent: ModelOpponent, **kwargs: Any
) -> SteppedVecEnv:
    return SteppedVecEnv(
        num_envs=num_envs,
        http_url="http://fake",
        transport=server.transport,
        seed=0,
        opponent=opponent,
        game=TOY_GAME,
        **kwargs,
    )


def model_opponent(*args: Any, **kwargs: Any) -> ModelOpponent:
    return ModelOpponent(*args, game=TOY_GAME, **kwargs)


def idle(num_envs: int) -> np.ndarray:
    return actions(IDLE, num_envs)


class TestModelOpponent:
    """A frozen policy plays the opponent player, from that player's view."""

    def test_events_come_from_model_controls(self) -> None:
        """AC1.1: each request's opponent events are the mapping of the
        model's controls, for the observation of the opponent."""
        script = [(2, 0), (0, 1), (1, 1)]
        policy = ScriptedPolicy(*script)
        server = FakeTrainingServer()
        env = make_env(server, 2, model_opponent(lambda _: policy, lambda i, n: "m"))
        env.reset()

        observer = ToyObserver()
        chosen = ToyControls()
        sent = []
        for action in script * 2:
            expected_observations = [
                observer.build(
                    env.game_state(i),
                    env.opponent_id(i),
                    now_ms=env.sim_time_ms(i),
                    previous_controls=chosen,
                )
                for i in range(2)
            ]
            env.step(idle(2))
            rooms = server.step_requests()[-1]["rooms"]
            sent.append([rooms[i]["actions"][env.opponent_id(i)] for i in range(2)])
            np.testing.assert_array_equal(
                policy.observations[-1], np.stack(expected_observations)
            )
            chosen = TOY_GAME.controls_from_action(action)
        events = [[RIGHT], [LEFT, HOPS], [STOP, HOPS]] * 2
        assert sent == [[each, each] for each in events]
        assert policy.deterministic == [False] * 6
        env.close()

    def test_plays_at_model_decision_ticks(self) -> None:
        """AC2.2: a 12-tick model in rooms of 4 ticks per step sends events on
        server steps 1, 4 and 7 of an episode and on no other, and starts again
        from step 1 when the room's episode resets."""
        # Each decision sends an event
        policy = ScriptedPolicy(WALK_RIGHT, WALK_LEFT)
        server = FakeTrainingServer()
        opponent = model_opponent(
            lambda _: policy, lambda i, n: "m", decision_ticks=lambda _: 12
        )
        env = make_env(
            server,
            2,
            opponent,
            ticks_per_step=4,
            termination_config=ToyEnd(max_steps=9),
        )
        env.reset()
        for _ in range(18):
            env.step(idle(2))
        for room in range(2):
            received = server.rooms[room].received_actions
            assert len(received) == 18
            sent = [
                k + 1
                for k, events in enumerate(received)
                if env.opponent_id(room) in events
            ]
            # Two 9-step episodes: steps 1, 4 and 7 of each.
            assert sent == [1, 4, 7, 10, 13, 16]
        # One forward pass per decision, for both rooms at once.
        assert len(policy.observations) == 6
        env.close()

    def test_controls_are_mapped_in_the_rooms_sim_time(self) -> None:
        """The mapping gets each room's own sim time, not a shared one."""
        policy = ScriptedPolicy((1, 1))
        opponent = model_opponent(lambda _: policy, lambda i, n: "m")
        state = ToyState({"me": Walker(0.0, ready_ms=2000.0), "you": Walker(5.0)})
        assert opponent([state] * 2, ["me"] * 2, [1999, 2000]) == [[], ["hop"]]

    def test_stationary_episodes_send_nothing(self) -> None:
        """An env whose episode nobody plays gets no events and no forward pass."""
        policy = ScriptedPolicy(WALK_RIGHT, WALK_LEFT)
        server = FakeTrainingServer()
        opponent = model_opponent(
            lambda _: policy, lambda i, n: STATIONARY if i else "m"
        )
        env = make_env(server, 2, opponent)
        env.reset()
        for _ in range(4):
            env.step(idle(2))
        env.close()
        received = [
            [room.opponent_id in events for events in room.received_actions]
            for room in server.rooms
        ]
        assert received == [[True] * 4, [False] * 4]
        assert [len(o) for o in policy.observations] == [1] * 4

    def test_death_in_a_step_presses_held_controls_again(self) -> None:
        """The environment tells the opponent of a death that no state shows."""
        server = FakeTrainingServer()
        policy = ScriptedPolicy(WALK_RIGHT)
        env = make_env(
            server,
            1,
            model_opponent(lambda _: policy, lambda i, n: "m"),
            termination_config=ToyEnd(one_life=False),
        )
        env.reset()
        for step in range(4):
            if step == 1:
                server.kill_opponent(0)
            env.step(idle(1))
        env.close()
        assert [
            events.get(server.rooms[0].opponent_id)
            for events in server.rooms[0].received_actions
        ] == [[RIGHT], None, [RIGHT], None]

    def test_observation_is_from_opponent_viewpoint(self) -> None:
        """AC1.2: it equals the agent's with the two players' roles exchanged."""

        def state(first: str, second: str) -> ToyState:
            return ToyState({first: Walker(3.0, ready_ms=5500.0), second: Walker(9.0)})

        policy = ScriptedPolicy(IDLE)
        opponent = model_opponent(lambda _: policy, lambda i, n: "m")
        opponent([state("opponent", "agent")], ["opponent"], [5000])
        agents = ToyObserver().build(state("agent", "opponent"), "agent", 5000.0)
        np.testing.assert_array_equal(policy.observations[0][0], agents)
        assert agents.tolist() == [6.0, 0.0, 0.0, 0.5]

    def test_opponent_weights_frozen(self, tmp_path: Path) -> None:
        """AC1.3: a PPO update changes the learner and not the opponent."""
        registry = ModelRegistry(tmp_path / "registry")
        model_id = add_sb3_model(registry, seed=1, env=toy_spaces_env(), game=TOY)
        policies = FrozenPolicies(registry, "cpu", TOY)
        env = make_env(
            FakeTrainingServer(), 2, model_opponent(policies, lambda i, n: model_id)
        )
        learner = PPO("MlpPolicy", env, n_steps=32, batch_size=32, device="cpu")
        before = {k: v.clone() for k, v in policies(model_id).state_dict().items()}
        learner_before = {k: v.clone() for k, v in learner.policy.state_dict().items()}

        learner.learn(64)

        after = policies(model_id).state_dict()
        assert all(torch.equal(before[k], after[k]) for k in before)
        assert not any(p.requires_grad for p in policies(model_id).parameters())
        assert any(
            not torch.equal(learner_before[k], v)
            for k, v in learner.policy.state_dict().items()
        )
        env.close()

    def test_one_forward_pass_per_snapshot(self) -> None:
        """AC1.4: 8 envs on 3 snapshots take 3 batched passes a step."""
        policies = {name: ScriptedPolicy(WALK_RIGHT) for name in "abc"}
        env = make_env(
            FakeTrainingServer(),
            8,
            model_opponent(policies.__getitem__, lambda i, n: "abc"[i % 3]),
        )
        env.reset()
        for step in range(1, 4):
            env.step(idle(8))
            assert [len(p.observations) for p in policies.values()] == [step] * 3
        assert [len(p.observations[0]) for p in policies.values()] == [3, 3, 2]
        env.close()

    def test_each_env_gets_its_own_row(self) -> None:
        """Interleaved between two models, each env's model sees that env's
        state and that env's player gets the controls it chose."""

        class WalkByDistance:
            """Walks towards a player further than 5 away, and hops if it is not."""

            def __init__(self) -> None:
                self.observations: list[np.ndarray] = []

            def predict(
                self, observation: np.ndarray, *, deterministic: bool = False
            ) -> tuple[np.ndarray, Any]:
                self.observations.append(observation.copy())
                far = observation[:, 0] > 5
                return np.stack([1 + far, ~far], axis=1).astype(np.int64), None

        policies = {name: WalkByDistance() for name in "ab"}
        opponent = model_opponent(policies.__getitem__, lambda i, n: "ab"[i % 2])
        ways = [1.0, 9.0, 8.0, 2.0, 3.0, 7.0]
        states = [
            ToyState({f"me-{i}": Walker(0.0), f"you-{i}": Walker(way)})
            for i, way in enumerate(ways)
        ]
        sent = opponent(states, [f"me-{i}" for i in range(6)], [1000] * 6)

        assert sent == [["hop"], ["right"], ["right"], ["hop"], ["hop"], ["right"]]
        assert [
            [row[0] for row in policy.observations[0].tolist()]
            for policy in policies.values()
        ] == [ways[::2], ways[1::2]]

    def test_model_chosen_anew_for_each_episode(self) -> None:
        """Only an env whose episode ended gets its next episode's opponent."""
        choices: list[tuple[int, int]] = []

        def choose(env_index: int, episode: int) -> str:
            choices.append((env_index, episode))
            return f"model-{env_index}-{episode}"

        server = FakeTrainingServer()
        policy = ScriptedPolicy(WALK_RIGHT)
        opponent = model_opponent(lambda _: policy, choose)
        env = make_env(server, 2, opponent, termination_config=ToyEnd(max_steps=100))
        env.reset()
        env.step(idle(2))
        server.kill_agent(1)
        env.step(idle(2))
        assert choices == [(0, 0), (1, 0), (1, 1)]
        assert [opponent.model_id(i) for i in range(2)] == ["model-0-0", "model-1-1"]
        # Env 0's model still walks right; env 1's starts from no controls.
        env.step(idle(2))
        assert [o[0][1] for o in policy.observations[-2:]] == [1.0, 0.0]
        env.close()

    def test_loading_a_policy_leaves_the_random_state_alone(
        self, tmp_path: Path
    ) -> None:
        """SB3 seeds torch with a loaded model's own seed, which would make the
        learner sample the same actions after every opponent it loads."""
        registry = ModelRegistry(tmp_path / "registry")
        for _ in range(2):
            add_sb3_model(registry, seed=5)
        samples = []
        for model_id in ("ppo_gen_000", "ppo_gen_001"):
            FrozenPolicies(registry, "cpu")(model_id)
            samples.append(torch.rand(4))
        assert not torch.equal(*samples)

    @pytest.mark.parametrize("envs", [1, 3])
    def test_usable_before_the_first_reset(self, envs: int) -> None:
        opponent = model_opponent(
            lambda _: ScriptedPolicy(WALK_RIGHT), lambda i, n: "m"
        )
        state = ToyState({"a": Walker(0.0), "b": Walker(1.0)})
        events = opponent([state] * envs, ["a"] * envs, [0] * envs)
        assert events == [["right"]] * envs
