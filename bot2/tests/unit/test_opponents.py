"""Unit tests for the opponent stages, against an in-memory server."""

import pytest

from bot.gym import SteppedVecEnv, make_opponent, stationary_opponent
from bot.gym.opponents import SELF_PLAY, evaluation_stage
from tests.unit.fake_training_server import FakeTrainingServer
from tests.unit.toy_game import IDLE, ToyGame, actions


class TestMakeOpponent:
    def test_stationary(self) -> None:
        assert make_opponent("stationary") is stationary_opponent

    @pytest.mark.parametrize("stage", ["ppo_gen_000", SELF_PLAY])
    def test_no_stage(self, stage: str) -> None:
        """Self-play is an opponent to train against, not a stage of its own."""
        with pytest.raises(ValueError, match="stationary") as excinfo:
            make_opponent(stage)
        assert repr(stage) in str(excinfo.value)

    def test_evaluation_stage(self) -> None:
        assert evaluation_stage(SELF_PLAY) == "stationary"
        assert evaluation_stage("stationary") == "stationary"

    def test_stationary_sends_nothing(self) -> None:
        server = FakeTrainingServer()
        env = SteppedVecEnv(
            num_envs=2,
            http_url="http://fake",
            transport=server.transport,
            game=ToyGame(),
            opponent=make_opponent("stationary"),
        )
        env.reset()
        env.step(actions(IDLE, 2))
        for room in server.step_requests()[-1]["rooms"]:
            assert not room.get("actions")
        env.close()
