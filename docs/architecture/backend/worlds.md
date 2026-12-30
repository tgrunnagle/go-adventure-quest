# Worlds

> **Covers**: What of a game is saved, when it is written, how a world goes to sleep and wakes, the
> database, and what happens without it.
>
> **Code**: [`backend/pkg/engine/server/worlds.go`](../../../backend/pkg/engine/server/worlds.go),
> [`backend/pkg/engine/server/world_saver.go`](../../../backend/pkg/engine/server/world_saver.go),
> [`backend/pkg/engine/world.go`](../../../backend/pkg/engine/world.go),
> [`backend/pkg/store/store.go`](../../../backend/pkg/store/store.go),
> [`backend/pkg/quest/saved.go`](../../../backend/pkg/quest/saved.go)
>
> **Related**: [Server, rooms and events](rooms.md), [HTTP API](http-api.md),
> [Concurrency](concurrency.md), [Items of the quest](items.md), [The seam between the engine and the
> game](ruleset.md)

- **World**: a place with a code, a password and a name, which outlasts its rooms.
- **Awake**: a world is awake while it has a room, and **asleep** otherwise. Then it is only in the database.

With `DATABASE_URL`, every room that is not a training room is the room of a world. A create makes a new world,
and a join with the code and password of one that is asleep wakes it. Without the variable the server says so
once in its log, a game ends with its room, and nothing else is different. Rooms of a game whose rules are
no `SavedRuleset` are never worlds.

## What is saved

Each world is one JSON document (`worldDocument`), written whole each time:

| Part | Content |
|---|---|
| `version` | The version of the format, `worldVersion` |
| `name`, `password` | Those of the room. The code is the key of the row |
| `map`, `scriptedEnemies` | As the create gave them |
| `state` | What `SavedRuleset.Save()` returns. The engine does not read it |

The state of the quest (`savedState`) has a version of its own, every item with its ID, kind, and its place on the
ground or the username of its holder, and for each username the equipped item and the checkpoint.

**Not saved:** health, [stamina](defence.md#stamina), places, attacks, rolls, [guards](defence.md#the-guard) and staggers of heroes, enemies, bolts, kills and other statistics, and who the game
master is. In a world that wakes, all enemies are at home, and a hero starts at its checkpoint with full health and stamina, and its guard down.

**Another version:** a server refuses to open a document with a version, an item, a map or a checkpoint that it does not know
(see [Waking](#waking)). So a change of the format needs a new version, and the code has to go on reading the older ones.

## Saving

After each tick, input, join and leave the room asks its rules whether what is saved has changed
(`Changed()`), and if so takes a new document in the same hold of `simLock` (`saveChangesLocked()`). A rename does it
too. The document gets the next **revision** of the world, a number that only grows, and goes to the
`worldSaver`, without waiting.

The saver writes one document after another. Of each world only the newest waits, so a world that changes often
costs one write at a time. A write takes at most 3 s (`DATABASE_TIMEOUT`), and one that failed is repeated after a second.
A write with a revision that is not newer than the saved one changes nothing. So one that was given up, and
reaches the database late, does no harm.

A server that is killed loses what was not yet written: with a database that answers, a small part of a second.
On SIGTERM or Ctrl-C the server closes the rooms of all worlds and writes what waits, for at most 5 s
(`Server.Shutdown()`). From then on no create and no wake begins. Those under way are refused,
and the server waits for them first, as the world of such a create is then deleted.

## A new world

A create answers when the world is saved. It draws a code, keeps a place for the room under it
(`RoomManager.reserve()`), and writes the first document with that code. If that takes over 3 s or fails, the
create gets 503, and there is no room. The write may still have been done, or arrive later, so the server also deletes the
world, by a write without a document and with the highest revision, which waits as long as the database is gone.

**Codes:** the server reads the codes of all worlds at its start and keeps them in memory. No room gets the code
of a world, asleep or awake, and a world keeps its code for good. The password of a world has 8 characters.

## Leaving

Who exits, or has had [no connection for 60 s](rooms.md#without-a-connection), leaves its world, and its hero
keeps its items and its checkpoint for the next join with its name. A server that starts knows no players of the
one before: it refuses their `RejoinGame` with "Room not found", and takes their join. The page does that [by
itself](../frontend/react-app.md#the-way-back).

## Going to sleep

The cleanup removes the room of a world for the same reasons as [any other](rooms.md#server). Before that it
saves the world once more and waits for the database without holding a lock. Then it [closes the
room](rooms.md#closing-a-room), but only if nothing changed and nobody came meanwhile. If the world cannot be written,
the room stays, and the cleanup tries again a minute later. So while the database is gone, no world that is awake is lost.

## Waking

A join looks for a room with the code first, and then for a world (`wakeWorld()`):

1. It reads the world and checks the password. A wrong one gets 403, and the world stays asleep. Why a world cannot be opened
   is only told with the right password. If the saved password cannot be read, the answer has no reason, and the log has it.
   A join as a [spectator](rooms.md#spectators) with the right password is refused here with 400, and the world stays asleep.
2. It keeps a place for the room, which counts for the limits of 50 rooms and of 10 open rooms of the client. The client that wakes a
   world counts as the creator of its room.
3. It reads the world again, as it may have been awake since, and makes a room with a new ID from it. The room has exactly the
   items of the document, and not those of the map file.

Others that join meanwhile wait for the same room, so a world has at most one. A world that the server cannot open, such as one
whose map is gone, gets 409 with the reason, and stays as it is: a server that knows the map again opens it.

## The database

[`store`](../../../backend/pkg/store/store.go) has all the SQL, on `pgx`. The engine only knows the interface
`engine.WorldStore`. There are two tables:

| Table | Columns |
|---|---|
| `server` | One row: `version` of the tables, and `number` of the server that has the database |
| `worlds` | `code` (key), `revision`, `document`. Without a document the world is deleted. The row goes at the next start of a server |

`Open()` waits up to 30 s for the database. In one transaction it brings the tables up to date with `migrations`,
which only grow at their end, and takes the database over. It refuses tables of a newer version, and the server then does not start.
No error and no line of the log has the URL or a part of it.

`docker-compose.yaml` runs Postgres next to the game server ([local deployment](../../agents/deployment.md)).
`task be:test:db` runs the tests that need a database.

### One server for a database

The server that started last has the database. `Open()` raises `number` and remembers it, and each write names it
in the same statement: a write of a server that started earlier changes nothing, even if it was under way. Such a server notices by its next write
or at the next look, every 5 s (`DATABASE_CHECK_INTERVAL`), and then stops (`Server.DatabaseTaken()`, `serve()` in
[main.go](../../../backend/main.go)). It must not be started again beside the other, or it takes the database back.

For the same reason a server with [peers](concurrency.md#several-pods) cannot have a database: with
`BACKEND_PEERS_HOST` and `DATABASE_URL` it does not start.

### While the database is gone

| What | Happens |
|---|---|
| Worlds that are awake | Play on. Their newest documents are written once the database is back |
| Joining them | Works, also after everybody has left |
| A create, or a join that would wake a world | 503 within 3 s |
| Training and stepped rooms | Nothing changes |
| The log | One line at most once a minute |
