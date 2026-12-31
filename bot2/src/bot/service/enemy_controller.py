"""Plays the enemies of live rooms of the quest with trained models.

The game server asks for a controller with `POST /enemies/control` and takes it back by
closing the connection (see docs/architecture/backend/enemy-control.md).
"""

from __future__ import annotations

import asyncio
import json
import logging
from collections import OrderedDict
from collections.abc import Callable, Collection, Mapping
from typing import Any

import numpy as np
import websockets
from websockets import ClientConnection
from websockets.exceptions import ConnectionClosed, WebSocketException

from bot.client.game_client import room_ws_url
from bot.game.quest import Quest
from bot.game.quest.controls import QuestControls, control_events
from bot.game.quest.state import ActorState, QuestState
from bot.service.enemy_assignment import EnemyModel

MAX_CONTROLLED_ROOMS = 10
"""The most rooms whose enemies one service plays: as many as it can decide for in time
(see "Limits" in docs/architecture/bot/enemy-service.md)."""

UPDATE_TIMEOUT_SEC = 30.0
"""How long a room may send no update before the controller leaves it. The server sends
a full one every 10 s."""

KEEPALIVE_SEC = 5.0
"""How long the controller sends nothing at most. The server gives it up after 15 s."""

ANSWER_TIMEOUT_SEC = 10.0
"""How long the server may take to connect, and to answer the request for control."""

_REMEMBERED_ROOMS = 1000

logger = logging.getLogger(__name__)


class ControlRefusedError(Exception):
    """The game server does not give control of a room."""


class RoomObjects:
    """The object states of a room, as the updates give them.

    Updates can arrive in another order than the server read them in. What an update says
    of an object is dropped if a newer one about that object was applied, as the browser
    client does (`GameStateManager.js`).

    Attributes:
        states: The objects by ID
        version: How many updates have been applied
        is_complete: Whether a full update was among them, so that no object is unknown
    """

    def __init__(self) -> None:
        self.states: dict[str, Any] = {}
        self.version = 0
        # The newest full update, which says something about every object
        self._full_seq = 0
        # By object, the newest update that named it, if newer than the full one
        self._seqs: dict[str, int] = {}

    def apply(self, update: Mapping[str, Any]) -> None:
        """Apply the payload of a GameState message."""
        seq: int = update["seq"]
        states: Mapping[str, Any] = update.get("objectStates") or {}
        gone = [object_id for object_id, state in states.items() if state is None]
        if update.get("fullUpdate"):
            gone += [object_id for object_id in self.states if object_id not in states]
        for object_id in gone:
            if not self._is_late(object_id, seq):
                self.states.pop(object_id, None)
        for object_id, state in states.items():
            if self._is_late(object_id, seq):
                continue
            if state is not None:
                self.states[object_id] = state
            self._seqs[object_id] = seq
        if update.get("fullUpdate") and seq > self._full_seq:
            self._full_seq = seq
            self._seqs = {i: s for i, s in self._seqs.items() if s > seq}
        self.version += 1

    @property
    def is_complete(self) -> bool:
        return self._full_seq > 0

    def _is_late(self, object_id: str, seq: int) -> bool:
        return seq < max(self._full_seq, self._seqs.get(object_id, 0))


class EnemyController:
    """Plays the engaged enemies of one room, over a connection of its own.

    Each model decides at its own interval for all enemies of its kinds at once. An enemy
    that is not engaged follows its script whatever it is sent, so it gets nothing.
    """

    def __init__(
        self,
        room_id: str,
        ws_url: str,
        assignment: Mapping[str, EnemyModel],
        *,
        on_control: Callable[[], None] | None = None,
        update_timeout_sec: float = UPDATE_TIMEOUT_SEC,
        keepalive_sec: float = KEEPALIVE_SEC,
    ) -> None:
        """Initialize the controller.

        Args:
            room_id: The room
            ws_url: The game server's WebSocket URL
            assignment: The model of each kind that has one
            on_control: Called once the server has given control
            update_timeout_sec: See UPDATE_TIMEOUT_SEC
            keepalive_sec: See KEEPALIVE_SEC
        """
        self.room_id = room_id
        self._url = room_ws_url(ws_url, room_id)
        self._on_control = on_control
        self._update_timeout_sec = update_timeout_sec
        self._keepalive_sec = keepalive_sec
        self._models = {model.model_id: model for model in assignment.values()}
        self._model_of_kind = {
            kind: model.model_id for kind, model in assignment.items()
        }
        self._quest = Quest()
        self._observer = self._quest.new_observer()
        self._objects = RoomObjects()
        self._map_size = (0, 0)
        # The state of the version it was built from, for the models that decide on it
        self._state: tuple[int, QuestState] | None = None
        self._sent_at = 0.0

    async def run(self, control_token: str) -> str:
        """Take control of the room's enemies and play them until the room is lost.

        Returns:
            Why it was lost

        Raises:
            ControlRefusedError: If the server refuses the token
            OSError, WebSocketException: If the server cannot be reached
        """
        async with websockets.connect(
            self._url, open_timeout=ANSWER_TIMEOUT_SEC
        ) as connection:
            async with asyncio.timeout(ANSWER_TIMEOUT_SEC):
                await self._take_control(connection, control_token)
            if self._on_control is not None:
                self._on_control()
            reading = asyncio.create_task(self._read(connection))
            tasks: list[asyncio.Task[Any]] = [
                reading,
                asyncio.create_task(self._keep_alive(connection)),
                *(
                    asyncio.create_task(self._play(connection, model))
                    for model in self._models.values()
                ),
            ]
            try:
                # The one that ends first ends the others: a model that fails must not
                # leave its enemies standing with the room still under control
                done, _ = await asyncio.wait(tasks, return_when=asyncio.FIRST_COMPLETED)
                for task in done:
                    if isinstance(task.exception(), ConnectionClosed):
                        return "its connection closed"
                    task.result()
                return reading.result()
            finally:
                for task in tasks:
                    task.cancel()
                await asyncio.gather(*tasks, return_exceptions=True)

    async def _take_control(
        self, connection: ClientConnection, control_token: str
    ) -> None:
        await connection.send(
            _message(
                "ControlEnemies",
                {"roomId": self.room_id, "controlToken": control_token},
            )
        )
        answer = json.loads(await connection.recv())
        payload = answer.get("payload") or {}
        if (
            answer.get("type") != "ControlEnemiesResponse"
            or payload.get("success") is not True
        ):
            raise ControlRefusedError(payload.get("error") or "no answer to it")
        self._map_size = (payload["mapSizeX"], payload["mapSizeY"])
        self._sent_at = asyncio.get_running_loop().time()

    async def _read(self, connection: ClientConnection) -> str:
        """Apply the updates until none comes any more, and return why."""
        loop = asyncio.get_running_loop()
        try:
            async with asyncio.timeout(self._update_timeout_sec) as patience:
                async for message in connection:
                    data = json.loads(message)
                    if data["type"] == "GameState":
                        self._objects.apply(data["payload"])
                        patience.reschedule(loop.time() + self._update_timeout_sec)
        except TimeoutError:
            return f"it got no update for {self._update_timeout_sec:g} s"
        except ConnectionClosed:
            pass
        return "its connection closed"

    async def _play(self, connection: ClientConnection, model: EnemyModel) -> None:
        """Send the enemies of a model their controls at each of its intervals.

        Without a new update it sends the last ones again: an enemy goes back to its
        script 500 ms after its last input.
        """
        loop = asyncio.get_running_loop()
        interval = model.decision_interval_ms / 1000
        due = loop.time()
        decided_on = -1
        actors: dict[str, list[dict[str, Any]]] = {}
        while True:
            if self._objects.is_complete and self._objects.version != decided_on:
                decided_on = self._objects.version
                actors = self.decide(model)
            if actors:
                await self._send(connection, actors)
            # A decision that came too late does not make the next ones come at once
            due = max(due + interval, loop.time())
            await asyncio.sleep(due - loop.time())

    def decide(self, model: EnemyModel) -> dict[str, list[dict[str, Any]]]:
        """The actions of each engaged enemy that a model plays, by the enemy's ID."""
        state = self._current_state()
        enemies = [e for e in state.enemies.values() if self._plays(model, e)]
        if not enemies:
            return {}
        # The quest's observation has no time in it
        observations = np.stack(
            [self._observer.build(state, enemy.actor_id, 0.0) for enemy in enemies]
        )
        # Drawn from the policy, as in the evaluation that the metadata records
        actions, _ = model.model.predict(observations, deterministic=False)
        return {
            enemy.actor_id: control_events(QuestControls.from_action(action.tolist()))
            for enemy, action in zip(enemies, actions, strict=True)
        }

    def _plays(self, model: EnemyModel, enemy: ActorState) -> bool:
        return (
            enemy.engaged
            and not enemy.dead
            and self._model_of_kind.get(enemy.kind) == model.model_id
        )

    def _current_state(self) -> QuestState:
        version = self._objects.version
        if self._state is None or self._state[0] != version:
            # Blocks never change, so they are read once, when there are any
            previous = self._state[1] if self._state else None
            objects = {
                object_id: state
                for object_id, state in self._objects.states.items()
                if previous is None or state["objectType"] != "block"
            }
            state = self._quest.parse_state(
                objects, self._quest.player_ids(objects), previous, self._map_size
            )
            self._state = (version, state)
        return self._state[1]

    async def _keep_alive(self, connection: ClientConnection) -> None:
        loop = asyncio.get_running_loop()
        while True:
            wait = self._sent_at + self._keepalive_sec - loop.time()
            if wait > 0:
                await asyncio.sleep(wait)
            else:
                await self._send(connection, {})

    async def _send(
        self, connection: ClientConnection, actors: Mapping[str, Any]
    ) -> None:
        self._sent_at = asyncio.get_running_loop().time()
        await connection.send(_message("ActorActions", {"actors": actors}))


class EnemyManager:
    """The controllers of the service, at most one for each room.

    It logs when a room comes under control and when it is lost or refused, and not each
    request: the game server asks again every 10 s.
    """

    def __init__(
        self,
        assignment: Mapping[str, EnemyModel],
        ws_url: str,
        max_rooms: int = MAX_CONTROLLED_ROOMS,
    ) -> None:
        """Initialize the manager.

        Args:
            assignment: The model of each kind that has one
            ws_url: The game server's WebSocket URL
            max_rooms: The most rooms to control at once
        """
        self._assignment = dict(assignment)
        self._ws_url = ws_url
        self._max_rooms = max_rooms
        self._controllers: dict[str, asyncio.Task[None]] = {}
        # Replaced controllers that are still closing their connection
        self._closing: set[asyncio.Task[None]] = set()
        # What was last logged of a room, for the rooms seen last
        self._logged: OrderedDict[str, bool] = OrderedDict()

    @property
    def rooms(self) -> Collection[str]:
        """The rooms that have a controller, or get one."""
        return self._controllers.keys()

    def control(self, room_id: str, control_token: str) -> int:
        """Start to control the enemies of a room, and return the HTTP status.

        202 if it starts, 409 if no kind has a model, and 503 at the limit of rooms.
        """
        if not self._assignment:
            self._log(room_id, False, "no kind of enemy has a model")
            return 409
        # The server asks only without a controller, so one that is left has lost the room
        old = self._controllers.pop(room_id, None)
        if old is not None:
            self._closing.add(old)
            old.add_done_callback(self._closing.discard)
            old.cancel()
        if len(self._controllers) >= self._max_rooms:
            self._log(
                room_id, False, f"the limit of {self._max_rooms} rooms is reached"
            )
            return 503
        task = asyncio.create_task(self._run(room_id, control_token))
        self._controllers[room_id] = task
        task.add_done_callback(lambda done: self._forget(room_id, done))
        return 202

    async def shutdown(self) -> None:
        """Leave every room."""
        tasks = [*self._controllers.values(), *self._closing]
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)

    async def _run(self, room_id: str, control_token: str) -> None:
        controller = EnemyController(
            room_id,
            self._ws_url,
            self._assignment,
            on_control=lambda: self._log(room_id, True, ""),
        )
        try:
            reason = await controller.run(control_token)
        except ControlRefusedError as e:
            reason = f"the game server refused: {e}"
        except (OSError, WebSocketException) as e:
            reason = f"no connection to the game server: {type(e).__name__}"
        except Exception:
            logger.exception("The controller of room %s failed", room_id)
            reason = "an error"
        self._log(room_id, False, reason)

    def _forget(self, room_id: str, task: asyncio.Task[None]) -> None:
        if self._controllers.get(room_id) is task:
            del self._controllers[room_id]

    def _log(self, room_id: str, controlled: bool, reason: str) -> None:
        if self._logged.get(room_id) is controlled:
            return
        self._logged[room_id] = controlled
        self._logged.move_to_end(room_id)
        if len(self._logged) > _REMEMBERED_ROOMS:
            self._logged.popitem(last=False)
        if controlled:
            logger.info("Controls the enemies of room %s", room_id)
        else:
            logger.info("Does not control the enemies of room %s: %s", room_id, reason)


def _message(message_type: str, payload: Mapping[str, Any]) -> str:
    return json.dumps({"type": message_type, "payload": payload})
