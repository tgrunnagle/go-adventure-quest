# Control of enemies in live games

> **Covers**: How the Bot Service controls the enemies of a live room: which rooms, the control token, the
> messages, what a controller may do, and what happens without one.
>
> **Code**: [`backend/pkg/engine/server/enemy_control.go`](../../../backend/pkg/engine/server/enemy_control.go),
> [`backend/pkg/engine/types/api_types.go`](../../../backend/pkg/engine/types/api_types.go)
>
> **Related**: [Controlled enemies](enemies.md#controlled-enemies), [WebSocket protocol](websocket.md),
> [HTTP API](http-api.md), [the Bot Service's side](../bot/enemy-service.md), [Server, rooms and events](rooms.md),
> [SIEM events and client limits](siem-and-limits.md)

## Overview

An **enemy controller** is a connection of the Bot Service that sends inputs for the enemies of one room.
The server asks the Bot Service for one, and gives it a **control token** to connect with. Nothing waits for
it: an enemy without inputs follows its script, so a room plays the same whether the Bot Service is slow,
refuses, stops or does not exist.

An enemy here is an actor that takes actions and that no player plays (`enemyIDs()`), so the engine names no
game. Each [zone](zones.md) of a world is a room of its own here. A [script-only enemy](enemies.md#script-only-enemies) takes none, so it is not one. Only the quest has any. An enemy's state key `ctl` says whether outside inputs move it now (see
[controlled enemies](enemies.md#controlled-enemies)).

## Which rooms

The server asks for a room while all of these hold:

- The room had such enemies when it was created, is no training room (stepped ones included), and was not created
  with `scriptedEnemies: true` (`GameRoom.trainedEnemies`, which never changes).
- A person is connected to it.
- It has no controller.

`scriptedEnemies` is a field of [`POST /api/createGame`](http-api.md). The lobby does not offer it; the
browser tests that need the script set it.

## The request

`runEnemyControl()` looks once a second which rooms need a controller, on a goroutine of its own, so
neither a create nor a tick waits for it. It sends, on another goroutine for each room:

```
POST <BOT_SERVICE_URL>/enemies/control
{"room_id": "<room ID>", "control_token": "<token>"}
```

The Bot Service answers 202 and connects afterwards, 409 without a model for any enemy, or 503 at its limit
of rooms. Whatever the answer, the server asks for the same room again after 10 s
(`requestInterval`) if it still has no controller. The server closes a connection to the
Bot Service after 2 s without a request (`botServiceIdleTimeout`), before the service does so after 5 s: a request
sent just then would be lost.

**Control token:** each request has a new random token, which replaces the one before. It is good for one
room and one use, and is no player's token. It goes to the Bot Service only: into no response to a client,
no update, no log and no SIEM event.

## Messages

| Type | From | Payload |
|------|------|---------|
| `ControlEnemies` | Bot Service | `{roomId, controlToken}` |
| `ControlEnemiesResponse` | Server | `{success, error, mapSizeX, mapSizeY}`, before any update. A full update follows it |
| `ActorActions` | Bot Service | `{actors: {<enemyId>: [action, ...]}}`, at most 16 actions per enemy |

The controller opens `/ws?roomId=<roomId>` like any client, so with [several
pods](concurrency.md#several-pods) it reaches the pod that holds the room. An action is that of a [training
step](training-step.md#training-step-api).

`ControlEnemies` fails with "Room not found" for an unknown room and with "Invalid control token" for a
token that is wrong, used, replaced or missing. The second is a [denied
access](siem-and-limits.md#siem-events) with the operation `control`; the first is not, as a room can end
before the Bot Service connects. A connection that is in a room
already gets "Connection is already in a room", and stays what it is.

`ActorActions` works only from the current controller of the room; from any other connection it does nothing.
All actions of a message are applied in one hold of `simLock`. The server drops, without an answer:

- an ID that is no enemy of the room that takes actions, so also that of a hero, a marauder, a hunter or the Warden;
- the actions of an enemy that has more than 16, or that are no list of actions;
- an action that the game does not know. The enemy's other actions count.

The server ignores every other message of a controller.

### A taunt

An enemy that a hero [taunts](progression.md#challenge) follows its script for 6 s, and then the inputs again. Actions that arrive in that time are not
refused, but do nothing, and `ctl` is false. The controller is not told. A model does not see whom an enemy is after, so it could not
obey a taunt by itself.

## What a controller is not

It is a `Connection` of the room with `isController` set, and gets each update of the whole map. But it:

- is no player: it takes no place in the room and is in no list;
- is no connected person, and nothing it does is activity (`isBot` is set too). So the
  [cleanup](rooms.md#server) removes a room after the same time with and without a controller, and closes
  the controller's connection then (`forgetRoomLocked()`).

## Losing the controller

The server takes a controller out of its room when its connection closes, or when it has sent nothing for
15 s (`silenceTimeout`), and then closes the connection. A controller with nothing to do so sends an
`ActorActions` without actors from time to time. The next request follows as soon as 10 s have passed since
the last one.

Its enemies go back to their script by themselves, 500 ms after their last input.

**Log:** the server logs when a room's enemies come under control and when they go back to their script, with
the reason, and not each attempt: ten failed requests in a row are one line (`enemyControl.logged`).

`serverLock` guards what the server knows of the controllers (`Server.enemyControls`). Tests shorten the
times and choose who is asked with `enemyControlSettings`.
