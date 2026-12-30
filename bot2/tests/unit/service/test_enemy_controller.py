"""The controller of the enemies of a live room, against a fake game server."""

import asyncio
import logging
from collections.abc import AsyncGenerator, Callable, Mapping
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Any, cast

import numpy as np
import pytest

from bot.game.quest import Quest
from bot.service.enemy_assignment import EnemyModel, load_enemy_assignment
from bot.service.enemy_controller import (
    EnemyController,
    EnemyManager,
    RoomObjects,
)
from bot.training.registry import ModelRegistry
from tests.unit.fake_quest_server import (
    ARCHER,
    ARENA_WALLS,
    BRUTE,
    ENEMIES,
    SKELETON,
    actor_state,
)
from tests.unit.registry_models import add_quest_model
from tests.unit.service.fake_game_server import FakeGameServer

CONTROL_FOR_SEC = 0.5
"""How long an input keeps an enemy under control (`controlFor` of the server)."""

SHIPPED_ENEMY_MODELS = Path(__file__).parents[3] / "models" / "enemies"

SHIELDBEARER = "enemy-9-9"

TOKEN = "the-control-token"  # noqa: S105  of a fake server


def room(engaged: tuple[str, ...] = tuple(ENEMIES), **fields: Any) -> dict[str, Any]:
    """All objects of an arena with one hero, and these enemies engaged."""
    return {
        **ARENA_WALLS,
        "hero": actor_state("hero", "hero"),
        **{
            i: actor_state("enemy", i, **enemy, eng=i in engaged, **fields)
            for i, enemy in ENEMIES.items()
        },
    }


class StubModel:
    """Always looks to one of the 16 directions, and notes what it is asked."""

    def __init__(self, look: int) -> None:
        self.look = look
        self.shapes: list[tuple[int, ...]] = []

    def predict(
        self, observation: np.ndarray, *, deterministic: bool = False
    ) -> tuple[np.ndarray, None]:
        self.shapes.append(observation.shape)
        return np.tile([1, self.look, 0], (len(observation), 1)), None


def enemy_model(model: StubModel, interval_ms: int) -> EnemyModel:
    return EnemyModel(f"model-{model.look}", cast("Any", model), interval_ms)


def looks(actions: list[dict[str, Any]]) -> list[float]:
    return [a["direction"] for a in actions if a["type"] == "direction"]


async def until(condition: Callable[[], object], timeout: float = 5.0) -> None:
    async with asyncio.timeout(timeout):
        while not condition():
            await asyncio.sleep(0.005)


@asynccontextmanager
async def controlling(
    server: FakeGameServer, assignment: Mapping[str, EnemyModel], **settings: float
) -> AsyncGenerator[asyncio.Task[str], None]:
    """A controller that has control of the room "room"."""
    has_control = asyncio.Event()
    controller = EnemyController(
        "room", server.ws_url, assignment, on_control=has_control.set, **settings
    )
    task = asyncio.create_task(controller.run(TOKEN))
    try:
        async with asyncio.timeout(5):
            await has_control.wait()
        yield task
    finally:
        task.cancel()
        await asyncio.gather(task, return_exceptions=True)


def every_kind(model: EnemyModel) -> dict[str, EnemyModel]:
    return dict.fromkeys(("skeleton", "archer", "brute"), model)


class TestEnemyController:
    async def test_takes_control_with_the_token(self) -> None:
        async with FakeGameServer() as server:
            async with controlling(server, every_kind(enemy_model(StubModel(0), 80))):
                pass
        [(path, payload)] = server.control_requests
        assert path == "/ws?roomId=room"
        assert payload == {"roomId": "room", "controlToken": TOKEN}

    async def test_keeps_control_without_updates(self, tmp_path: Path) -> None:
        """AC2.5: a model of the registry controls every engaged enemy, and goes on for
        2 s in which no update comes, without a gap in which the server would give an
        enemy back to its script."""
        model_id = add_quest_model(ModelRegistry(tmp_path), decision_ticks=20)
        (tmp_path / "assignment.yaml").write_text(
            f"{{skeleton: {model_id}, archer: {model_id}, brute: {model_id}}}"
        )
        loop = asyncio.get_running_loop()
        async with FakeGameServer() as server:
            async with controlling(server, load_enemy_assignment(tmp_path)):
                await server.send_update(1, room(), full=True)
                await until(lambda: server.actor_actions)
                start = loop.time()
                await asyncio.sleep(2)
                end = loop.time()

        for enemy in ENEMIES:
            times = [t for t, actors in server.actor_actions if actors.get(enemy)]
            assert len(times) >= 5
            gaps = np.diff([start, *(t for t in times if t > start), end])
            assert gaps.max() < CONTROL_FOR_SEC
        quest = Quest()
        for _, actors in server.actor_actions:
            for actions in actors.values():
                assert 0 < len(actions) <= 16
                for action in actions:
                    assert quest.event_to_json(action)["type"] in ("key", "direction")

    async def test_ignores_a_late_update(self) -> None:
        """AC2.5: what an update says of an object it has newer news of."""
        async with FakeGameServer() as server:
            async with controlling(server, every_kind(enemy_model(StubModel(0), 20))):
                await server.send_update(5, room((SKELETON,)), full=True)
                await until(lambda: server.actor_actions)
                not_engaged = room(())[SKELETON]
                await server.send_update(4, {SKELETON: not_engaged})
                await server.send_update(3, {SKELETON: None})
                await server.send_update(2, room(()), full=True)
                # In order, and it says nothing of the skeleton
                await server.send_update(6, {ARCHER: room((ARCHER,))[ARCHER]})
                await until(lambda: ARCHER in server.actor_actions[-1][1])
                assert set(server.actor_actions[-1][1]) == {SKELETON, ARCHER}

                await server.send_update(7, {SKELETON: not_engaged})
                await until(lambda: set(server.actor_actions[-1][1]) == {ARCHER})

    async def test_decides_only_on_a_complete_room(self) -> None:
        """An update of single objects can come before the full one, without the walls."""
        model = StubModel(0)
        async with FakeGameServer() as server:
            async with controlling(server, every_kind(enemy_model(model, 20))):
                await server.send_update(1, {SKELETON: room()[SKELETON]})
                await asyncio.sleep(0.2)
                assert model.shapes == []
                await server.send_update(2, room(), full=True)
                await until(lambda: model.shapes)

    async def test_only_engaged_enemies_or_nothing(self) -> None:
        """With no engaged enemy it sends an empty message, so as not to count as gone."""
        async with FakeGameServer() as server:
            async with controlling(
                server, every_kind(enemy_model(StubModel(0), 20)), keepalive_sec=0.1
            ):
                dead = room() | {
                    i: s | {"dead": True, "eng": False}
                    for i, s in room().items()
                    if s and s["objectType"] == "enemy"
                }
                await server.send_update(1, dead, full=True)
                await until(lambda: len(server.actor_actions) >= 3)
                assert all(actors == {} for _, actors in server.actor_actions)
                times = [t for t, _ in server.actor_actions]
                assert np.diff(times).min() > 0.05

                await server.send_update(2, {BRUTE: room((BRUTE,))[BRUTE]})
                await until(lambda: set(server.actor_actions[-1][1]) == {BRUTE})

    async def test_each_kind_has_its_model(self) -> None:
        """AC4.3: each enemy gets the decisions of the model of its kind, at the interval
        of that model, and one of a kind without a model gets none."""
        fast, slow = StubModel(2), StubModel(7)
        assignment = {
            "skeleton": enemy_model(fast, 100),
            "archer": enemy_model(slow, 300),
        }
        async with FakeGameServer() as server:
            async with controlling(server, assignment):
                updates = 0
                async with asyncio.timeout(10):
                    while updates < 100:
                        updates += 1
                        await server.send_update(updates, room(), full=updates == 1)
                        await asyncio.sleep(0.02)

        def sent(enemy: str) -> list[tuple[float, list[float]]]:
            return [
                (t, looks(actors[enemy]))
                for t, actors in server.actor_actions
                if enemy in actors
            ]

        for enemy, model, interval in ((SKELETON, fast, 0.1), (ARCHER, slow, 0.3)):
            times = [t for t, _ in sent(enemy)]
            assert np.median(np.diff(times)) == pytest.approx(interval, rel=0.25)
            directions = [d for _, ds in sent(enemy) for d in ds]
            assert np.allclose(directions, model.look * np.pi / 8)
        assert sent(BRUTE) == []

    async def test_shieldbearer_follows_its_script(self) -> None:
        """AC1.7 of issue #33: with the shipped assignment the older kinds are controlled,
        and nothing is sent for a shieldbearer that is engaged and guards."""
        objects = room() | {
            SHIELDBEARER: actor_state(
                "enemy",
                SHIELDBEARER,
                kind="shieldbearer",
                eng=True,
                act="guard",
                st=63,
                mst=100,
            )
        }
        assignment = load_enemy_assignment(SHIPPED_ENEMY_MODELS)
        async with FakeGameServer() as server:
            async with controlling(server, assignment):
                await server.send_update(1, objects, full=True)
                await until(lambda: len(server.actor_actions) >= 5)
        controlled = [set(actors) for _, actors in server.actor_actions]
        assert controlled[-1] == set(ENEMIES)
        assert not any(SHIELDBEARER in actors for actors in controlled)

    async def test_one_decision_for_all_enemies_of_a_model(self) -> None:
        model = StubModel(1)
        async with FakeGameServer() as server:
            async with controlling(server, every_kind(enemy_model(model, 50))):
                await server.send_update(1, room(), full=True)
                await until(lambda: server.actor_actions)
        assert set(server.actor_actions[0][1]) == set(ENEMIES)
        assert model.shapes == [(3, Quest.observation_size)]

    async def test_leaves_when_no_update_comes(self) -> None:
        async with FakeGameServer() as server:
            async with controlling(
                server,
                every_kind(enemy_model(StubModel(0), 20)),
                update_timeout_sec=0.3,
            ) as task:
                await server.send_update(1, room(), full=True)
                async with asyncio.timeout(5):
                    assert await task == "it got no update for 0.3 s"
                await until(lambda: not server.connections)

    async def test_leaves_when_the_connection_closes(self) -> None:
        async with FakeGameServer() as server:
            async with controlling(
                server, every_kind(enemy_model(StubModel(0), 20))
            ) as task:
                await server.close_connections()
                async with asyncio.timeout(5):
                    assert await task == "its connection closed"

    async def test_a_failing_model_ends_the_control(self) -> None:
        class Broken(StubModel):
            def predict(self, *_: Any, **__: Any) -> tuple[np.ndarray, None]:
                raise RuntimeError("broken")

        async with FakeGameServer() as server:
            async with controlling(
                server, every_kind(enemy_model(Broken(0), 20))
            ) as task:
                await server.send_update(1, room(), full=True)
                async with asyncio.timeout(5):
                    with pytest.raises(RuntimeError, match="broken"):
                        await task
                await until(lambda: not server.connections)


class TestRoomObjects:
    @staticmethod
    def _apply(*updates: tuple[int, bool, dict[str, Any]]) -> dict[str, Any]:
        objects = RoomObjects()
        for seq, full, states in updates:
            objects.apply({"seq": seq, "fullUpdate": full, "objectStates": states})
        return objects.states

    def test_in_order(self) -> None:
        assert self._apply(
            (1, True, {"a": 1, "b": 1, "c": 1}), (2, False, {"a": 2, "b": None})
        ) == {"a": 2, "c": 1}
        assert self._apply((1, True, {"a": 1, "b": 1}), (2, True, {"a": 2})) == {"a": 2}

    def test_late_updates(self) -> None:
        # A late full update knows neither what came nor what went after it
        assert self._apply(
            (1, True, {"a": 1, "gone": 1, "b": 1}),
            (3, False, {"a": 3, "new": 3, "gone": None}),
            (2, True, {"a": 2, "gone": 2, "b": 2}),
        ) == {"a": 3, "new": 3, "b": 2}
        # And one older than the last full one says nothing
        assert self._apply((5, True, {"a": 5}), (4, False, {"a": 4, "b": 4})) == {
            "a": 5
        }


class TestEnemyManager:
    async def test_limit_replacement_and_log(
        self, caplog: pytest.LogCaptureFixture
    ) -> None:
        caplog.set_level(logging.DEBUG, logger="bot")

        def lines(room_id: str) -> list[str]:
            return [m for m in caplog.messages if f"enemies of room {room_id}" in m]

        async with FakeGameServer() as server:
            manager = EnemyManager(
                every_kind(enemy_model(StubModel(0), 20)), server.ws_url, max_rooms=2
            )
            assert manager.control("a", TOKEN) == 202
            assert manager.control("b", TOKEN) == 202
            await until(lambda: len(server.control_requests) == 2)
            for _ in range(3):
                assert manager.control("c", TOKEN) == 503
            # The server asks again for a room that it has taken back
            assert manager.control("a", TOKEN) == 202
            await until(lambda: len(server.control_requests) == 3)
            await until(lambda: len(server.connections) == 2)

            # A place becomes free with the room
            await server.close_connections()
            await until(lambda: not manager.rooms)
            assert manager.control("c", TOKEN) == 202
            await until(lambda: len(lines("c")) == 2)
            await manager.shutdown()
            await until(lambda: not server.connections)

        assert lines("c") == [
            "Does not control the enemies of room c: the limit of 2 rooms is reached",
            "Controls the enemies of room c",
        ]
        assert lines("b") == [
            "Controls the enemies of room b",
            "Does not control the enemies of room b: its connection closed",
        ]
        assert TOKEN not in caplog.text

    async def test_refused_or_unreachable(
        self, caplog: pytest.LogCaptureFixture
    ) -> None:
        caplog.set_level(logging.INFO, logger="bot")
        async with FakeGameServer() as server:
            server.control = {"success": False, "error": "Invalid control token"}
            manager = EnemyManager(
                every_kind(enemy_model(StubModel(0), 20)), server.ws_url
            )
            for _ in range(2):
                assert manager.control("a", TOKEN) == 202
                await until(lambda: not manager.rooms)
        assert manager.control("b", TOKEN) == 202
        await until(lambda: not manager.rooms)
        assert [m for m in caplog.messages if "enemies of room" in m] == [
            "Does not control the enemies of room a: the game server refused: "
            "Invalid control token",
            next(m for m in caplog.messages if "room b: no connection" in m),
        ]
