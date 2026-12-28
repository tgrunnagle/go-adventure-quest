"""The training framework plays any game through its `GameAdapter`."""

import ast
import json
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any

import httpx
import numpy as np
import pytest
from gymnasium import spaces

import bot
from bot.adapter import GameAdapter, Seats, Stats, StepScore
from bot.game import GAME
from bot.gym.model_opponent import ModelOpponent
from bot.gym.stepped_env import SteppedVecEnv

TICKS_PER_STEP = 4


class ToyScorer:
    """The agent is paid for its steps, and wins at the slime's position."""

    def reset(self, state: dict[str, int], stats: Stats, seats: Seats) -> None:
        self.seats = seats
        self.steps = 0

    def score(self, state: dict[str, int], stats: Stats) -> StepScore:
        agent = self.seats.agent_id
        walked = stats[agent]["steps"] - self.steps
        self.steps = stats[agent]["steps"]
        won = state[agent] >= state[self.seats.opponent_ids[0]]
        return StepScore(
            walked, won, False, "touched" if won else None, frozenset({agent})
        )

    def episode_stats(self) -> dict[str, int]:
        return {"steps": self.steps}

    def episode_info(self) -> dict[str, Any]:
        return {"steps": self.steps}


class ToyMatch:
    dead_stay_dead = False

    def new_scorer(self) -> ToyScorer:
        return ToyScorer()


class ToyObserver:
    """The distance to the other player, and the controls chosen last."""

    def observation_space(self) -> spaces.Box:
        return spaces.Box(-100.0, 100.0, (2,), np.float32)

    def build(
        self,
        state: dict[str, int],
        player_id: str,
        now_ms: float,
        previous_controls: int | None = None,
    ) -> np.ndarray:
        other = next(p for player, p in state.items() if player != player_id)
        return np.array([other - state[player_id], previous_controls], np.float32)


class ToyGame:
    """Two players on a line. The one control is the direction: left, none, right. A
    state is the position of each player, controls are a direction of -1 to 1."""

    name = "toy"
    action_dims = (3,)
    observation_size = 2
    required_stats = ("steps",)

    def new_observer(self, config: Any | None = None) -> ToyObserver:
        return ToyObserver()

    def new_match(self, *_: Any, **__: Any) -> ToyMatch:
        return ToyMatch()

    def player_ids(self, objects: Mapping[str, Any]) -> list[str]:
        return [i for i, state in objects.items() if state["objectType"] == "walker"]

    def parse_state(
        self,
        objects: Mapping[str, Any],
        player_ids: Sequence[str],
        previous: dict[str, int] | None,
        canvas_size: tuple[int, int],
    ) -> dict[str, int]:
        return {p: objects[p]["position"] for p in player_ids}

    def team(self, state: dict[str, int], player_id: str) -> int | None:
        return None

    def no_controls(self) -> int:
        return 0

    def controls_from_action(self, action: Sequence[int]) -> int:
        return int(action[0]) - 1

    def map_controls(
        self,
        previous: int,
        wanted: int,
        state: dict[str, int],
        player_id: str,
        now_ms: float,
    ) -> list[str]:
        if previous == wanted:
            return []
        return [{-1: "left", 0: "stop", 1: "right"}[wanted]]

    def controls_in_effect(
        self, wanted: int, state: dict[str, int], player_id: str
    ) -> int:
        return wanted

    def controls_after_death(self, in_effect: int) -> int:
        return 0

    def event_to_json(self, event: str) -> dict[str, Any]:
        return {"type": event}


class ToyServer:
    """A server of one room of the toy, 10 apart at the start."""

    def __init__(self) -> None:
        self.actions: list[dict[str, Any]] = []
        self.sim_time_ms = 0
        self._start()

    def _start(self) -> None:
        self.positions = {"agent": 0, "slime": 10}
        self.directions = {"agent": 0, "slime": 0}
        self.steps = {"agent": 0, "slime": 0}

    def handle(self, request: httpx.Request) -> httpx.Response:
        room = {"success": True, "roomId": "room", "roomCode": "CODE"}
        match request.url.path:
            case "/api/createGame":
                answer = {
                    **room,
                    "roomName": "room",
                    "roomPassword": "word",
                    "playerId": "agent",
                    "playerToken": "token",
                    "canvasSizeX": 80,
                    "canvasSizeY": 60,
                }
            case "/api/joinGame":
                answer = {
                    **room,
                    "playerId": "slime",
                    "isSpectator": False,
                    "playerToken": "other",
                    "canvasSizeX": 80,
                    "canvasSizeY": 60,
                }
            case _:
                answer = self._step(json.loads(request.content))
        return httpx.Response(200, json=answer)

    def _step(self, body: dict[str, Any]) -> dict[str, Any]:
        entry = body["rooms"][0]
        if entry.get("reset"):
            self._start()
        elif not entry.get("close"):
            self.actions.append(entry.get("actions", {}))
            for player, actions in entry.get("actions", {}).items():
                for action in actions:
                    self.directions[player] = {"left": -1, "stop": 0, "right": 1}[
                        action["type"]
                    ]
            for player, direction in self.directions.items():
                self.positions[player] += direction
                self.steps[player] += abs(direction)
            self.sim_time_ms += 20 * TICKS_PER_STEP
        return {
            "success": True,
            "rooms": [
                {
                    "roomId": "room",
                    "simTimeMs": self.sim_time_ms,
                    "objectStates": {
                        "tree": {"objectType": "tree"},
                        **{
                            p: {"objectType": "walker", "position": x}
                            for p, x in self.positions.items()
                        },
                    },
                    "playerStats": {p: {"steps": n} for p, n in self.steps.items()},
                }
            ],
        }


class WalkLeft:
    """A policy of the toy that always walks left."""

    def __init__(self) -> None:
        self.observations: list[list[float]] = []

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, Any]:
        self.observations.extend(observation.tolist())
        return np.zeros((len(observation), 1), dtype=np.int64), None


def test_another_game_plays_in_the_stepped_env() -> None:
    """A game that shares nothing with the archery, against a model of its own."""
    game: GameAdapter = ToyGame()
    server, policy = ToyServer(), WalkLeft()
    env = SteppedVecEnv(
        num_envs=1,
        http_url="http://toy",
        ticks_per_step=TICKS_PER_STEP,
        transport=httpx.MockTransport(server.handle),
        opponent=ModelOpponent(lambda _: policy, lambda *_: "model", game=game),
        game=game,
    )
    assert env.action_space == spaces.MultiDiscrete([3])
    assert np.asarray(env.reset()).tolist() == [[10.0, 0.0]]

    right = np.array([[2]])
    for step in range(1, 5):
        observation, rewards, dones, _ = env.step(right)
        assert np.asarray(observation).tolist() == [[10.0 - 2 * step, 1.0]]
        assert rewards.tolist() == [1.0]
        assert not dones[0]
    observation, _, dones, infos = env.step(right)

    assert dones[0]
    assert infos[0]["terminal_observation"].tolist() == [0.0, 1.0]
    assert infos[0]["termination_reason"] == "touched"
    assert infos[0]["episode"]["steps"] == 5
    assert infos[0]["episode"]["r"] == 5.0
    # The next episode has begun, with nothing held
    assert np.asarray(observation).tolist() == [[10.0, 0.0]]
    # The scorer says that the agent dies each step, so its key is pressed again. The
    # opponent's is still held
    assert server.actions == [
        {"agent": [{"type": "right"}], "slime": [{"type": "left"}]},
        *[{"agent": [{"type": "right"}]}] * 4,
    ]
    assert policy.observations == [
        [-10.0, 0.0],
        *[[-10.0 + 2 * i, -1.0] for i in range(1, 5)],
    ]
    env.close()


@pytest.mark.parametrize(
    "module",
    [
        "adapter.py",
        "gym/stepped_env.py",
        "gym/model_opponent.py",
        "bots/neural_net_bot.py",
        "training/lineups/vec_env.py",
        "training/registry/model_registry.py",
        "training/opponent_pool.py",
        "training/imitation.py",
        "training/imitation_labels.py",
    ],
)
def test_framework_knows_the_game_by_its_adapter_only(module: str) -> None:
    source = Path(bot.__path__[0], module).read_text(encoding="utf-8")
    imported = {
        node.module
        for node in ast.walk(ast.parse(source))
        if isinstance(node, ast.ImportFrom) and node.module
    }
    assert imported, "no imports found"
    assert [name for name in imported if name.startswith("bot.game.")] == []


def test_the_archery_is_the_game() -> None:
    assert GAME.new_observer().observation_space().shape == (GAME.observation_size,)
    held = GAME.controls_from_action([0] * len(GAME.action_dims))
    assert held == GAME.no_controls()
