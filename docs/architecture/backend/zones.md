# Zones and passages

> **Covers**: The zones of a world, the passages between them, travel between fires, the gates in them, the way of a hero from one zone to another, and
> what belongs to a zone and what to the world.
>
> **Code**: [`backend/pkg/engine/server/zones.go`](../../../backend/pkg/engine/server/zones.go),
> [`backend/pkg/engine/server/world.go`](../../../backend/pkg/engine/server/world.go),
> [`backend/pkg/engine/server/party.go`](../../../backend/pkg/engine/server/party.go),
> [`backend/pkg/quest/passage.go`](../../../backend/pkg/quest/passage.go),
> [`backend/pkg/quest/travel.go`](../../../backend/pkg/quest/travel.go),
> [`backend/pkg/quest/gate.go`](../../../backend/pkg/quest/gate.go),
> [`backend/pkg/engine/game_maps/catalog.go`](../../../backend/pkg/engine/game_maps/catalog.go)
>
> **Related**: [Worlds](worlds.md), [Server, rooms and events](rooms.md), [Maps](maps.md), [WebSocket
> protocol](websocket.md), [Concurrency](concurrency.md), [The quest](quest.md)

- **Zone**: one map of a [world](worlds.md), with a room of its own while the world is awake.
- **Passage**: a place of a map that leads to a passage of another zone.
- **Gate**: a wall across a way in a zone, until a hero opens it for good at its **lever**, or until its boss falls.
- **First zone**: the zone that a world began with. New heroes start there.

The first zone and all maps that passages lead to, from zone to zone, are the zones of a world
(`Catalog.Zones()`). In the quest a world has the Vale, the Moor, the Crypt and the [Drowned Parish](maps.md#the-maps-of-the-quest), in a row. No passage
leads to the Arena or the Ruins, so a world on one of them has one zone, as has every training and stepped room:
`Room.Passages()` is empty there, and the rules put no passage in the room.

## What belongs to what

The rooms of a world share one `world` object ([world.go](../../../backend/pkg/engine/server/world.go)), also
without a database, and also the only room of a training game.

| The world has | Each zone has |
|---|---|
| Code, password, name, `scriptedEnemies`, the map it began with | A room with an ID, a tick loop and a sim clock |
| Its members, at most 16 in all zones together | The members that are in it, and the ones that see each other |
| For each [hero](worlds.md#whose-hero-it-is) its items, its weapon, its experience, its attributes, its skills, its [facts](npcs.md#facts-and-conditions), its checkpoint and all [fires](#travel) that it has touched, with their zones | The items on its ground, its enemies, its bolts and its gates, and which [bosses](boss.md) have left their weapon |
| The newest saved state of every zone and hero, and the revision | A [game master](game-master.md#game-master) of its own |

- All zones open together when a world is made or wakes, and close together when nobody is in any of them. So a
  world that cannot be opened is refused at the join, and never at a passage.
- A world counts as one room for the [limits](http-api.md#http-api) of 50 rooms and of 10 open ones of a client. The
  room manager finds each zone by its ID, and by the code the first one.
- The [rules for names and accounts](rooms.md#usernames) hold for all zones together: one that has a connection is taken in every
  zone, and one without can be taken over from any. Then every zone gets a full update, since
  the one before may have been in another zone than the one who joins.
- Everybody hears of all others in the world by name and zone, and of the places of the heroes in the own zone, in
  [`Party`](websocket.md#websocket-protocol) messages, which count through all zones.
- A rename by the game master of any zone renames the world, and every zone gets a full update.
- [Bot players](bot-api.md#bot-players) belong to the zone that they are in: only its people list them, and only its game
  master removes them.
- The Bot Service [controls the enemies](enemy-control.md) of each zone with people as those of a room of its own.
- An enemy or a bolt never leaves its zone. A zone without people goes on ticking.

**Where who joins comes in** (`chooseZone()`): in the zone of its checkpoint, and without one in the first zone.

## Passages

The metadata of a map lists its [passages](maps.md#passages), each with the cell of its middle and an arrival. In a
room each is an object of type `passage`, with the place and, as `name`, the name of the map that it leads to.

- A living hero whose middle is within 24 px (`PassageTouchPx`) of a passage goes through it at the end of the tick, also in a
  roll or an attack, which ends. So does one that came as near on its way in the tick (`passageBetween()`), or it would
  get past the passage in a long tick of a slow server.
- It arrives on a free place at the arrival of the passage on the other side. It has to be off all passages once
  before it can use one (`Actor.onPassage`), so nobody that is pushed onto a passage goes to and fro.
- **It keeps** its items, [experience, attributes, skills](progression.md), [facts](npcs.md#facts-and-conditions), weapon, health, stamina, [mana](spells.md#mana), [cooldowns](progression.md#active-skills), broken guard, view and statistics (`luggage`), and its ID and token. The delays of its
  inputs go along too, so its [hold](defence.md#the-hold) is as long as before.
- **It loses** what it does at that moment, the blows on it that are not settled yet, and its held keys. The page sends
  those again.
- A dead hero comes to life at its checkpoint, or at the start of the first zone. If that is in another zone, it goes there
  when its time has come, with its statistics.

## Travel

A **fire** is a checkpoint. A hero keeps every one that it has touched, in all zones (`Actor.fires`, [fires.go](../../../backend/pkg/quest/fires.go)), and has
their IDs as the state key `fires`, in the order in which it first touched them. They are [saved](worlds.md#what-is-saved) with it, and its checkpoint is always
among them. `Room.ZoneMaps()` gives the rules the maps of the other zones, by which they know which fires there are.

From one fire it can travel to any other that it has touched, in its own zone and in another one ([travel.go](../../../backend/pkg/quest/travel.go)).
`{"type": "travel", "target": <ID of a checkpoint>}` asks for it, which an enemy cannot. The next tick does it or drops it (`beginTravel()`):

- **From where:** a hero can travel only if it is alive and within 36 px (`CheckpointTouchPx`) of a fire, and not within 36 px of the one that it names. It must not be in an attack, a roll or a
  stagger, and no enemy of the zone may have it as its target. The state key `hunted` of a hero says whether one has.
- **The fire becomes its checkpoint**, and it arrives there at a free place, as after a death, but with all that it
  keeps in a [passage](#passages). What it does at that moment ends in the same way.
- **In its zone** it is there in that tick. The way there counts as none, so it goes through no passage in between.
- **To another zone** it departs at the end of the tick, as at a passage but without one ([the way of a hero](#the-way-of-a-hero)). If the room does not let it
  go it is due again in each tick, and until it has gone the fire beside it does not become its checkpoint again (`travels.isLeaving`). If it dies first, it
  goes the way of the dead, to the fire that it chose.
- **Not again for 3 s** (`TravelEvery`), which go on through zones (`luggage`), so that no page makes two zones send full updates all the time.

`TestTravel_*` has the rules ([travel_test.go](../../../backend/pkg/quest/travel_test.go)) and two heroes at once, a room that lets nobody go and a world that
closes ([the one of the server](../../../backend/pkg/engine/server/travel_test.go)), and `travel.spec.js` the page.

## Gates

The metadata of a map lists its [gates](maps.md#gates). In a room each is an object of type `gate` with the `pts` of its corners, as a
block has them, the place of its `lever`, if it has one, and whether it is `open`. It has no bounding shape, so every player gets it, wherever its hero is, as every block.

- **Closed** it is a wall for everybody: actors, charges, bolts and the sight of enemies stop at it, as at a block, and so does
  [path finding](enemies.md#path-finding).
- **It opens** as soon as a living hero is within 36 px (`LeverTouchPx`) of the lever with no wall and no closed gate in between, for
  everybody in the same tick (`pullLevers()`). So a gate whose lever is on one side of it cannot be opened from the other.
- **One with a boss** has no lever, and no hero can open it. It opens in the tick in which the [boss](boss.md) falls (`openBossGates()`), and is open
  exactly while that boss is in `bossesLeft` of its zone, which is what is saved: also after the boss is back, and in a zone from before the map had the gate.
  `gate-crypt-way-on` is one: the Warden's, on the way from his hall to the Parish. A world that begins in the Parish alone, as in
  tests, has it closed too, so its heroes get no further than the room behind it.
- **It stays open**: the world [saves](worlds.md#what-is-saved) it. Only a reset, which there is in training and stepped rooms alone, closes it again.

`TestGate_*` ([gate_test.go](../../../backend/pkg/quest/gate_test.go)) has the rules, `TestWorld_GateStaysOpen` a restart of the server,
`TestShippedMaps_WayToParish` and `TestLoad_OldWorldWithParish` ([parish_test.go](../../../backend/pkg/quest/parish_test.go)) the way to the Parish,
and `crypt.spec.js` and `boss.spec.js` the page.

## The way of a hero

`Ruleset.AfterTick()` names who leaves (`TickResult.Departures`). The hero leaves in one hold of the `simLock` of one room, and
joins in one of the other. In between it is **on its way**: a member of the world that is in no room.

1. `letGoLocked()` first has what changed saved, and then takes the hero and its items out of the room. If
   the world is about to close it lets nobody go, and the hero is due again in the next tick.
2. `arrive()`, on a goroutine of its own, takes the player into the other room (`takeIn()`).
3. `playerMoved()` sends a full update to both rooms and one [SIEM event](siem-and-limits.md#siem-events), and
   `followPlayer()` moves each connection of the player to the new room.
4. `tellMove()` moves the connection and writes a [`RejoinGameResponse`](websocket.md#websocket-protocol) that the client
   did not ask for, in one hold of the connection's `WriteMutex`. So the message comes after the last update of the old
   room and before the first of the new one. A full update and a `Party` follow. The page goes on with the [numbers of its
   inputs](../frontend/prediction.md#the-numbers), as some may still be on their way to the old room.

While a player is on its way, which takes a moment unless a room is held up:

| What | Happens |
|---|---|
| The world | Stays awake. Its name stays taken, and it counts among the 16 |
| An input | Is dropped, without an error message |
| `ExitGame`, a lost connection, 60 s without one | Count once it has arrived |
| `RejoinGame` | The [login](login.md) and the token are checked at once. With the right one it waits for the arrival, and with a wrong one it is refused |
| A join that takes over the name | The player on its way is gone when it arrives, and the new one gets the hero |

A `RejoinGame` may name any room of the world: the answer's `roomId` is that of the zone that the player is in. Over
HTTP a token works only for the zone of its player, and gets 403 for the others.

## Tests

`TestPassage_*` ([passage_test.go](../../../backend/pkg/quest/passage_test.go)) has the rules, `TestZones_*` and
`TestWorld_*` ([zones_test.go](../../../backend/pkg/engine/server/zones_test.go)) the ways between rooms, and
`zones.spec.js` the page. `BenchmarkWorlds` runs 50 worlds of three, of four and of seven zones, each with a connected
player (copies of the Parish stand in for zones that the quest does not have), and reports how many ticks a second their rooms do:

```
cd backend && go test ./pkg/engine/server -run '^$' -bench BenchmarkWorlds -benchtime 10x
```
