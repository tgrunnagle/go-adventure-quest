"""An in-memory stand-in for the game server's stepped-room API.

`FakeTrainingServer` answers `GET /api/maps`, `POST /api/createGame`,
`POST /api/joinGame` and `POST /api/training/step` through an `httpx.MockTransport`, keeping each
room's sim clock, players and stats the way the server reports them. Tests
script its failures and deaths through its attributes, and read every request
it received from `requests`.

The step endpoint validates requests as the real handler does (ticks range;
a room list that is non-empty, at most 256 rooms and without repeats; a
token of one of the room's players; reset entries without actions; seeds
only on reset; close entries with nothing else; actions only for the room's
players, at most 16 each), so a client sending an invalid request fails in unit
tests too.

The toy game (`tests.unit.toy_game`) is played in the rooms: the players walk one unit per
step along a line, 10 apart at the start.

Deaths scripted with `kill_agent` and `kill_opponent` change only the stats:
the training rooms respawn a killed player within the tick, so a step never
reports a dead player there. `kill` is for free-for-all rooms, which do not
respawn: its victim is reported dead until the room's reset.
"""

import json
import uuid
from collections import Counter, defaultdict
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any

import httpx
import numpy as np

from tests.unit.toy_game import TOY, random_position, tree_state, walker_state

ROOM_WIDTH = 800
ROOM_HEIGHT = 600
TICK_MS = 20
MIN_TICKS_PER_STEP = 1
MAX_TICKS_PER_STEP = 50
MAX_TRAINING_STEP_ROOMS = 256
MAX_ACTIONS_PER_PLAYER = 16
START_SIM_TIME_MS = 1_700_000_000_000
"""Stepped rooms start their clock at a real-looking epoch time, not zero."""

MAPS: tuple[str, ...] = ("default", "cavern")
"""The maps `GET /api/maps` lists by default."""


@dataclass
class _FakeRoom:
    room_id: str
    room_code: str
    agent_id: str
    agent_token: str
    opponent_id: str = ""
    opponent_token: str = ""
    extra_opponent_ids: list[str] = field(default_factory=list)
    # Players in the room that no request from the env joined.
    ghost_ids: list[str] = field(default_factory=list)
    dead: set[str] = field(default_factory=set)
    sim_time_ms: int = START_SIM_TIME_MS
    closed: bool = False
    kills: dict[str, int] = field(default_factory=dict)
    deaths: dict[str, int] = field(default_factory=dict)
    # Where each player is, and which way it walks
    positions: dict[str, float] = field(default_factory=dict)
    moves: dict[str, int] = field(default_factory=dict)
    received_actions: list[dict[str, list[dict[str, Any]]]] = field(
        default_factory=list
    )

    def begin(self) -> None:
        """Put every player where it starts, with nothing counted and nobody dead."""
        self.kills = dict.fromkeys(self.kills, 0)
        self.deaths = dict.fromkeys(self.kills, 0)
        self.positions = {p: 10.0 * i for i, p in enumerate(self.kills)}
        self.moves = dict.fromkeys(self.kills, 0)
        self.dead.clear()

    def join(self, player_id: str) -> None:
        self.kills[player_id] = 0
        self.begin()


class FakeTrainingServer:
    """In-memory stepped rooms behind an `httpx.MockTransport`.

    Attributes:
        requests: (path, JSON body) of every request received, in order
        room_errors: Room index -> (error code, message) to report on the
            next step that lists the room
        sim_time_skew_ms: Room index -> extra milliseconds to add to the
            room's sim time on the next step
        step_status: HTTP status to answer the next step with, if set
        fail_step_transport: Raise a transport error on the next step
        stepped_disabled: Answer createGame as a server without the step API
        step_endpoint_missing: Answer the step endpoint with a 404
        random_states: Put the players at random places each step
        fail_setup_transport: Raise `setup_transport_error` on this many of the
            next createGame/joinGame requests, before handling them
        setup_transport_error: The transport error fail_setup_transport raises
        fail_setup_endpoint: Limit fail_setup_transport to this endpoint
        lose_setup_answer: Handle the next request to this endpoint
            ("/api/createGame" or "/api/joinGame"), then raise
            `httpx.ReadTimeout` instead of answering, as a lost answer does
        ghost_at_creation: Create the next room with a player in it that the
            env did not join, reported in its states and stats
        setup_error: Answer the next createGame with this HTTP 500 error text
        extra_objects: Room index -> object states added to every result of the
            room, by ID
        agent_state: Extra agent state fields reported on every result
        random_player_ids: Name players by random IDs, as the real server does,
            instead of readable ones
        ignores_disable_respawn: Answer createGame as a server from before
            disableRespawn, which does not echo it
        malform_next_step: Break the next step response: "non_json",
            "drop_room", "no_sim_time", "no_opponent", "old_player_stats" (stats
            without deaths), "extra_player" (a player the
            env did not join, in the first room's states and stats) or
            "extra_player_stats" (such a player in its stats only)
        before_step: Step request number (from 1, resets and closes counted) ->
            a callback run as that request arrives, before it is answered, so a
            test can script a step in the middle of an env step
        maps: The maps `GET /api/maps` lists
        fail_maps_transport: Raise `httpx.ConnectError` on this many of the next
            `GET /api/maps` requests
        maps_status: Answer every `GET /api/maps` with this HTTP status and an
            error, if set
        maps_body: Answer every `GET /api/maps` with this JSON body, if set
    """

    game = TOY
    """The game that `GET /api/maps` names."""

    def __init__(self, seed: int = 0) -> None:
        self.rooms: list[_FakeRoom] = []
        self.requests: list[tuple[str, dict[str, Any]]] = []
        self.room_errors: dict[int, tuple[str, str]] = {}
        self.sim_time_skew_ms: dict[int, int] = {}
        self.step_status: int | None = None
        self.fail_step_transport = False
        self.stepped_disabled = False
        self.step_endpoint_missing = False
        self.random_states = False
        self.fail_setup_transport = 0
        self.setup_transport_error: type[httpx.TransportError] = httpx.ConnectError
        self.fail_setup_endpoint: str | None = None
        self.lose_setup_answer: str | None = None
        self.ghost_at_creation = False
        self.setup_error: str | None = None
        self.extra_objects: defaultdict[int, dict[str, Any]] = defaultdict(dict)
        self.agent_state: dict[str, Any] = {}
        self.random_player_ids = False
        self.ignores_disable_respawn = False
        self.malform_next_step: str | None = None
        self.before_step: dict[int, Callable[[], None]] = {}
        self.maps: list[str] = list(MAPS)
        self.fail_maps_transport = 0
        self.maps_status: int | None = None
        self.maps_body: dict[str, Any] | None = None
        self._pending_agent_deaths: Counter[int] = Counter()
        self._pending_opponent_deaths: Counter[int] = Counter()
        self._rng = np.random.default_rng(seed)
        self.transport = httpx.MockTransport(self._handle)

    # ------------------------------------------------------------------
    # Scripting
    # ------------------------------------------------------------------

    def kill_agent(self, room_index: int) -> None:
        """Count one more death for the room's agent on its next step.

        Calls add up: a step can count several deaths, as a multi-tick step
        with instant respawn can.
        """
        self._pending_agent_deaths[room_index] += 1

    def kill_opponent(self, room_index: int) -> None:
        """Count one more agent kill (an opponent death) on the room's next step.

        Calls add up, like kill_agent.
        """
        self._pending_opponent_deaths[room_index] += 1

    def kill(self, room_index: int, killer_id: str, victim_id: str) -> None:
        """Count a kill between two players of a free-for-all room at once. The next
        step reports it, and the victim dead until the room's reset."""
        room = self.rooms[room_index]
        room.kills[killer_id] += 1
        room.deaths[victim_id] += 1
        room.dead.add(victim_id)

    def step_requests(self) -> list[dict[str, Any]]:
        """Bodies of the training step requests received, in order."""
        return [body for path, body in self.requests if path == "/api/training/step"]

    def room_index(self, room_id: str) -> int:
        return next(i for i, r in enumerate(self.rooms) if r.room_id == room_id)

    # ------------------------------------------------------------------
    # Request handling
    # ------------------------------------------------------------------

    def _handle(self, request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content) if request.content else {}
        path = request.url.path
        self.requests.append((path, body))
        if path == "/api/maps":
            if self.fail_maps_transport:
                self.fail_maps_transport -= 1
                raise httpx.ConnectError("connection refused", request=request)
            return self._maps()
        if path in ("/api/createGame", "/api/joinGame"):
            return self._setup(request, path, body)
        if path == "/api/training/step":
            callback = self.before_step.pop(len(self.step_requests()), None)
            if callback is not None:
                callback()
            return self._step(request, body)
        return httpx.Response(404, text="404 page not found")

    def _maps(self) -> httpx.Response:
        if self.maps_status is not None:
            return httpx.Response(self.maps_status, json={"error": "maps unavailable"})
        if self.maps_body is not None:
            return httpx.Response(200, json=self.maps_body)
        return httpx.Response(
            200,
            json={
                "maps": [
                    {
                        "type": map_type,
                        "name": map_type.title(),
                        "game": self.game,
                        "canvas_size_x": ROOM_WIDTH,
                        "canvas_size_y": ROOM_HEIGHT,
                        "theme": "meadow",
                        "layout": ["....", "BBBB"],
                    }
                    for map_type in self.maps
                ]
            },
        )

    def _setup(
        self, request: httpx.Request, path: str, body: dict[str, Any]
    ) -> httpx.Response:
        """Answer createGame or joinGame, or fail it as the test scripted."""
        if self.fail_setup_transport and self.fail_setup_endpoint in (None, path):
            self.fail_setup_transport -= 1
            raise self.setup_transport_error("transport failure", request=request)
        if path == "/api/createGame":
            response = self._create_game(body)
        else:
            response = self._join_game(body)
        if self.lose_setup_answer == path:
            self.lose_setup_answer = None
            raise httpx.ReadTimeout("timed out reading the answer", request=request)
        return response

    def _create_game(self, body: dict[str, Any]) -> httpx.Response:
        if self.setup_error is not None:
            error, self.setup_error = self.setup_error, None
            return httpx.Response(500, json={"success": False, "error": error})
        if body.get("stepped") and self.stepped_disabled:
            return httpx.Response(
                400,
                json={
                    "success": False,
                    "error": "stepped rooms are disabled on this server; start it "
                    "with TRAINING_STEP_API_ENABLED=true to enable them",
                },
            )
        index = len(self.rooms)
        room = _FakeRoom(
            room_id=f"room-{index}",
            room_code=f"CODE{index}",
            agent_id=self._player_id(f"agent-{index}"),
            agent_token=f"token-{index}",
        )
        room.join(room.agent_id)
        if self.ghost_at_creation:
            self.ghost_at_creation = False
            ghost_id = self._player_id(f"ghost-{index}")
            room.ghost_ids.append(ghost_id)
            room.join(ghost_id)
        self.rooms.append(room)
        return httpx.Response(
            200,
            json={
                "success": True,
                "playerId": room.agent_id,
                "playerToken": room.agent_token,
                "roomId": room.room_id,
                "roomCode": room.room_code,
                "roomName": body["roomName"],
                "roomPassword": "pw",
                "canvasSizeX": ROOM_WIDTH,
                "canvasSizeY": ROOM_HEIGHT,
                "trainingMode": True,
                "stepped": True,
                **(
                    {"disableRespawn": True}
                    if body.get("disableRespawn") and not self.ignores_disable_respawn
                    else {}
                ),
            },
        )

    def _player_id(self, readable: str) -> str:
        return uuid.uuid4().hex if self.random_player_ids else readable

    def _join_game(self, body: dict[str, Any]) -> httpx.Response:
        room = next(r for r in self.rooms if r.room_code == body["roomCode"])
        player_id = f"opponent-{self.room_index(room.room_id)}"
        if room.opponent_id:
            player_id = self._player_id(
                f"{player_id}-{len(room.extra_opponent_ids) + 1}"
            )
            room.extra_opponent_ids.append(player_id)
        else:
            player_id = self._player_id(player_id)
            room.opponent_id = player_id
            room.opponent_token = f"opponent-token-{room.room_id}"
        room.join(player_id)
        return httpx.Response(
            200,
            json={
                "success": True,
                "playerId": player_id,
                "playerToken": room.opponent_token,
                "roomId": room.room_id,
                "roomCode": room.room_code,
                "isSpectator": False,
                "canvasSizeX": ROOM_WIDTH,
                "canvasSizeY": ROOM_HEIGHT,
            },
        )

    def _step(self, request: httpx.Request, body: dict[str, Any]) -> httpx.Response:
        if self.step_endpoint_missing:
            return httpx.Response(404, text="404 page not found")
        if self.fail_step_transport:
            self.fail_step_transport = False
            raise httpx.ConnectError("connection refused", request=request)
        if self.step_status is not None:
            status, self.step_status = self.step_status, None
            return httpx.Response(status, json={"success": False, "error": "boom"})

        invalid = self._invalid_request(body)
        if invalid is not None:
            return httpx.Response(400, json={"success": False, "error": invalid})
        ticks = int(body["ticksPerStep"])
        results: list[dict[str, Any]] = []
        for entry in body["rooms"]:
            index = self.room_index(entry["roomId"])
            room = self.rooms[index]
            entry_error = self._invalid_entry(room, entry)
            if entry_error is not None:
                code, message = entry_error
                results.append(
                    {"roomId": room.room_id, "errorCode": code, "error": message}
                )
                continue
            if index in self.room_errors:
                code, message = self.room_errors.pop(index)
                results.append(
                    {"roomId": room.room_id, "errorCode": code, "error": message}
                )
                continue
            if entry.get("close"):
                room.closed = True
                results.append({"roomId": room.room_id})
                continue
            if entry.get("reset"):
                room.begin()
                results.append(self._result(room, include_map=True, index=index))
                continue
            room.received_actions.append(entry.get("actions", {}))
            for player_id, events in entry.get("actions", {}).items():
                for event in events:
                    self._apply_event(room, player_id, event)
            for player_id, move in room.moves.items():
                room.positions[player_id] += move
            room.sim_time_ms += ticks * TICK_MS + self.sim_time_skew_ms.pop(index, 0)
            self._count_pending(index, room)
            results.append(self._result(room, include_map=False, index=index))
        return self._respond(results)

    def _count_pending(self, index: int, room: _FakeRoom) -> None:
        """Add what the test scripted for the room's next step to its stats."""
        agent_deaths = self._pending_agent_deaths.pop(index, 0)
        room.deaths[room.agent_id] += agent_deaths
        room.kills[room.opponent_id] += agent_deaths
        opponent_deaths = self._pending_opponent_deaths.pop(index, 0)
        room.deaths[room.opponent_id] += opponent_deaths
        room.kills[room.agent_id] += opponent_deaths

    @staticmethod
    def _apply_event(room: _FakeRoom, player_id: str, event: dict[str, Any]) -> None:
        """Take an input event of the toy game."""
        if event["type"] == "direction":
            room.moves[player_id] = int(event["direction"])

    @staticmethod
    def _invalid_request(body: dict[str, Any]) -> str | None:
        """The request-level errors the real handler answers with HTTP 400."""
        ticks = body.get("ticksPerStep")
        if not isinstance(ticks, int) or not (
            MIN_TICKS_PER_STEP <= ticks <= MAX_TICKS_PER_STEP
        ):
            return f"ticksPerStep must be between {MIN_TICKS_PER_STEP} and {MAX_TICKS_PER_STEP}"
        rooms = body.get("rooms") or []
        if not rooms:
            return "rooms must list at least one room"
        if len(rooms) > MAX_TRAINING_STEP_ROOMS:
            return f"rooms must list at most {MAX_TRAINING_STEP_ROOMS} rooms"
        ids = [entry.get("roomId") for entry in rooms]
        if len(set(ids)) != len(ids):
            return "a room is listed more than once"
        return None

    @staticmethod
    def _invalid_entry(
        room: _FakeRoom, entry: dict[str, Any]
    ) -> tuple[str, str] | None:
        """The per-room errors the real handler reports with an error code."""
        if room.closed:
            return ("not_found", "room not found")
        tokens = {room.agent_token, room.opponent_token}
        if not entry.get("playerToken") or entry.get("playerToken") not in tokens:
            return (
                "forbidden",
                "player token does not belong to a player of this room",
            )
        if entry.get("close") and (entry.keys() & {"reset", "seed", "actions"}):
            return ("invalid", "a close entry must not carry reset, seed or actions")
        if entry.get("reset") and entry.get("actions"):
            return ("invalid", "a reset entry must not carry actions")
        if not entry.get("reset") and "seed" in entry:
            return ("invalid", "seed is allowed only with reset")
        players = {room.agent_id, room.opponent_id, *room.extra_opponent_ids}
        for player_id, actions in entry.get("actions", {}).items():
            if player_id not in players:
                return ("invalid", f"actions name {player_id!r}, which is not a player")
            if len(actions) > MAX_ACTIONS_PER_PLAYER:
                return (
                    "invalid",
                    f"player {player_id!r} has {len(actions)} actions; at most "
                    f"{MAX_ACTIONS_PER_PLAYER} are allowed per step",
                )
        return None

    def _respond(self, results: list[dict[str, Any]]) -> httpx.Response:
        malform, self.malform_next_step = self.malform_next_step, None
        if malform == "non_json":
            return httpx.Response(200, text="<html>proxy error</html>")
        if malform == "drop_room":
            results = results[:-1]
        elif malform == "no_sim_time":
            results[0].pop("simTimeMs", None)
        elif malform == "no_opponent":
            room = self.rooms[self.room_index(results[0]["roomId"])]
            results[0]["objectStates"].pop(room.opponent_id, None)
        elif malform in ("extra_player", "extra_player_stats"):
            ghost_id = "ghost-player"
            if malform == "extra_player":
                results[0]["objectStates"][ghost_id] = walker_state(ghost_id)
            results[0]["playerStats"][ghost_id] = {"kills": 0, "deaths": 1}
        elif malform == "old_player_stats":
            for stats in results[0]["playerStats"].values():
                del stats["deaths"]
        return httpx.Response(200, json={"success": True, "rooms": results})

    def _result(self, room: _FakeRoom, include_map: bool, index: int) -> dict[str, Any]:
        if self.random_states:
            for player_id in room.positions:
                room.positions[player_id] = random_position(self._rng)
        states = {
            player_id: walker_state(player_id, position, dead=player_id in room.dead)
            for player_id, position in room.positions.items()
        }
        states[room.agent_id] |= self.agent_state
        if include_map:
            states |= {f"tree-{i}": tree_state(f"tree-{i}", 5.0 * i) for i in range(20)}
        states |= self.extra_objects[index]
        return {
            "roomId": room.room_id,
            "simTimeMs": room.sim_time_ms,
            # The real server's JSON encoder sorts them by ID.
            "objectStates": dict(sorted(states.items())),
            "playerStats": {
                player_id: {
                    "kills": room.kills[player_id],
                    "deaths": room.deaths[player_id],
                }
                for player_id in room.kills
            },
            "roomState": {"totalKills": sum(room.deaths.values())},
        }
