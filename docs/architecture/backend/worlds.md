# Worlds

> **Covers**: What of a game is saved, whose hero it is, which worlds need login, when a world is written, how it
> goes to sleep and wakes, the database, and what happens without it.
>
> **Code**: [`backend/pkg/engine/server/worlds.go`](../../../backend/pkg/engine/server/worlds.go),
> [`backend/pkg/engine/server/world.go`](../../../backend/pkg/engine/server/world.go),
> [`backend/pkg/engine/server/world_saver.go`](../../../backend/pkg/engine/server/world_saver.go),
> [`backend/pkg/engine/world.go`](../../../backend/pkg/engine/world.go),
> [`backend/pkg/store/store.go`](../../../backend/pkg/store/store.go),
> [`backend/pkg/quest/saved.go`](../../../backend/pkg/quest/saved.go)
>
> **Related**: [Zones and passages](zones.md), [Server, rooms and events](rooms.md), [HTTP API](http-api.md),
> [Concurrency](concurrency.md), [Items of the quest](items.md), [The seam between the engine and the
> game](ruleset.md)

- **World**: a place with a code, a password and a name, which outlasts its rooms. It has a room for each of
  its [zones](zones.md).
- **Awake**: a world is awake while it has rooms, and **asleep** otherwise. Then it is only in the database.

With `DATABASE_URL`, the world of every room that is not a training room is saved. A create makes a new world,
and a join with the code and password of one that is asleep wakes it. Without the variable the server says so
once in its log, a world ends with its rooms, and nothing else is different. The worlds of a game that is
no `SavedGame` are never saved.

## What is saved

Each world is one JSON document (`worldDocument`), written whole each time:

| Part | Content |
|---|---|
| `version` | The version of the format, `worldVersion`: 2 |
| `name`, `password` | Those of the world. The code is the key of the row |
| `map`, `scriptedEnemies` | The map of the first zone, and what the create said of the enemies |
| `zones` | For each zone, by its map, what the rules saved of it. The engine does not read it |
| `heroes` | For each [account or username](#whose-hero-it-is) that has anything, what the rules saved of it. The engine does not read it either |

In the quest both have a version of their own, `savedVersion`, which is 14 ([saved.go](../../../backend/pkg/quest/saved.go)):
- a zone (`savedZone`) has every item on its ground, with its ID, its kind and its place, and the IDs of its [gates](zones.md#gates) that heroes have opened (`openGates`), and the kinds of the [bosses](boss.md#what-it-leaves)
  that have left their weapon (`bossesLeft`), which also says which gates with a boss are open and how far the [main quest](main-quest.md) is;
- a hero (`savedHero`) has its items, the equipped one, its checkpoint with the zone of it, all [fires](zones.md#travel) that it has touched with their zones, its [experience](progression.md), and the points that it has spent on
  each [attribute](progression.md#attributes), the ranks of its [skills](progression.md#skills), and its [slots](progression.md#slots), also a skill
  that has a slot but no rank any more, and the [facts](npcs.md#facts-and-conditions) that its conversations have noted (`facts`). That of an account also has the
  `username` that its player had last.

So an item is in one place of the document. Who picks one up changes the zone and the hero, and both are saved in one document.

**Not saved:** health, [stamina](defence.md#stamina), [mana](spells.md#mana), places and zones, attacks, rolls, [guards](defence.md#the-guard) and staggers of heroes, enemies and their [slows](spells.md#slows), bolts, [cooldowns](progression.md#active-skills), kills and other statistics, and who the game
master is. In a world that wakes, all enemies are at home, also a dead boss, and a hero starts at its checkpoint with full health, stamina and mana, and its guard down.

**Another version:** a server refuses to open a document with a version, an item, a map or a checkpoint that it does not know
(see [Waking](#waking)). So a change of the format needs a new version, and the code has to go on reading the older ones.

- **Format 1**, from before there were zones, has one `state` for the whole world. `SavedGame.SplitWorld()` makes a zone and heroes
  of it, as only the rules can read it. The state of the quest has a version of its own there: in 1 a hero is its username, and in 2 it can
  be an account's. The server reads both. The world is saved in format 2 with its next change. A server from before refuses it then, with 409.
- **Versions 3 to 13 of the quest** have zones and heroes as now, and are read too. 13 is from before there were facts, so no hero has one. The version
  went up with them so that an older server refuses the world: it would lose the facts, and a hero could get its rewards again. 12 is
  also from before heroes kept the fires that they have touched, so each has its checkpoint as the only one. 11 is also from before
  there were the trees of Frost and Lightning, and 10 also from
  before there were Intelligence and the tree of Fire. The version went up with them so that an older server refuses the world, instead of freeing all points or ranks
  of a hero that has spent one there. 9 is also from before there were slots, so each hero gets its learned
  active skills in them, in the order of the file (`firstSlots()`). 8 is also from before there were bosses, so none has left
  its weapon. 7 is also from before there were active skills. The version
  went up with them so that an older server refuses the world, instead of freeing all ranks of a hero that has learned one. 6 is also from
  before there were gates, so all gates of its zones are closed, 5 also from before there were skills, so all skill points of its heroes are
  free, 4 also from before there were attributes, whose points are free too, and 3 also from before there was experience, so its heroes begin
  at level 1. Each zone is saved in version 14 when it opens, and each hero with its next change, so a document can have both. A server
  from before refuses it then, with 409.
- **A zone that a document does not have**, such as the Crypt in one from before there was a Crypt, opens as its map has it.
- **A gate that the map no longer has** is left out.
- **A touched fire that no map of the world has any more** is left out too (`savedFires()`).
- **A saved slot** is empty if its skill is gone or no active one, or has a slot before it (`readSlots()`).
- **A zone that the world no longer has**, because no passage leads there any more, is a reason to refuse the document, as its
  items would be lost.

## Whose hero it is

With [login](login.md) a hero belongs to an account, which is its subject at the provider. Without login it belongs to
a [username](rooms.md#usernames). The document says which with a key
(`engine.Owner`): `account:<subject>` or `username:<username>`. Who joins gets:

1. The hero of its account, whatever the account is called now. The hero then has the new name.
2. Otherwise a hero that has its username and no account yet, from a time without login. From then on it is the
   account's, and no other account gets it: `claimHeroLocked()` in [world.go](../../../backend/pkg/engine/server/world.go)
   gives it to the account in the hold of the lock that lets the player in.
3. Otherwise a new hero, also if another account's hero has the same name.

**Worlds that need login:** a server without login does not open a world in which a hero has an account
(`WorldState.HasAccounts()`): 409, and the world stays as it is. Anybody could type the name there. There is no way
back for such a world. One without such a hero opens with and without login.

**Without the accounts,** such as after the loss of Keycloak's volume, nobody can play the heroes that belong to them,
as new accounts have other subjects. So [back up both volumes](../../agents/deployment.md#docker-compose) together.

## Saving

After each tick, input, join and leave the room asks its rules what of the zone and of its heroes has
changed (`SavedRuleset.Save()`), and puts it into the state of the world in the same hold of `simLock`
(`saveChangesLocked()`). It also asks as it closes, and then for what the rules keep back until the next tick, too (`NoteChanges()`). A rename changes the world too. Each change gets the next **revision** of the world, a number that only grows, and a
document of the whole world with it goes to the `worldSaver`, without waiting. The `world` object has the newest state of every zone and hero,
also when the world is not saved: a hero that joins again gets what it had from there.

The saver writes one document after another. Of each world only the newest waits, so a world that changes often
costs one write at a time. A write takes at most 3 s (`DATABASE_TIMEOUT`), and one that failed is repeated after a second.
A write with a revision that is not newer than the saved one changes nothing. So one that was given up, and
reaches the database late, does no harm.

A server that is killed loses what was not yet written: with a database that answers, a small part of a second.
On SIGTERM or Ctrl-C the server closes all worlds and writes what waits, for at most 5 s
(`Server.Shutdown()`). From then on no create and no wake begins. Those under way are refused,
and the server waits for them first, as the world of such a create is then deleted.

## A new world

A create answers when the world is saved. It draws a code, keeps a place for the world under it
(`RoomManager.reserve()`), and writes the first document with that code. If that takes over 3 s or fails, the
create gets 503, and there is no world. The write may still have been done, or arrive later, so the server also deletes the
world, by a write without a document and with the highest revision, which waits as long as the database is gone.

**Codes:** the server reads the codes of all worlds at its start and keeps them in memory. No room gets the code
of a world, asleep or awake, and a world keeps its code for good. The password of a world has 8 characters.

## Leaving

Who exits, or has had [no connection for 60 s](rooms.md#without-a-connection), leaves its world, and its hero
keeps its items, its checkpoint, its fires, its experience, its attributes, its skills and its [facts](npcs.md#facts-and-conditions) for the next join of [its player](#whose-hero-it-is). A server that starts knows no players of the
one before: it refuses their `RejoinGame` with "Room not found", and takes their join. The page does that [by
itself](../frontend/react-app.md#the-way-back).

## Going to sleep

The cleanup removes the rooms of a world together, for the same reasons as [any other](rooms.md#server): what it asks of a room, such as
whether somebody is connected, it asks of all zones. Before that it
saves the world once more and waits for the database without holding a lock. Then it [closes the
world](rooms.md#closing-a-room), but only if nothing changed, nobody came meanwhile and nobody is on the way to another zone. If the world cannot be written,
the rooms stay, and the cleanup tries again a minute later. So while the database is gone, no world that is awake is lost.

## Waking

A join looks for a room with the code first, and then for a world (`wakeWorld()`):

1. It reads the world and checks the password. A wrong one gets 403, and the world stays asleep. Why a world cannot be opened
   is only told with the right password. If the saved password cannot be read, the answer has no reason, and the log has it.
   A join as a [spectator](rooms.md#spectators) with the right password is refused here with 400, and the world stays asleep.
2. It keeps a place for the world, which counts as one room for the limits of 50 rooms and of 10 open rooms of the client. The client that wakes a
   world counts as the creator of its rooms.
3. It reads the world again, as it may have been awake since, and makes a room with a new ID for each zone. A zone has exactly the
   items of the document, and not those of the map file, unless the document does not have the zone.

Others that join meanwhile wait for the same rooms, so a world is never awake twice. A world that the server cannot open, such as one
whose map is gone, or with heroes of accounts on a server without login, gets 409 with the reason, and stays
as it is: a server that knows the map again, or has a login, opens it.

## The database

[`store`](../../../backend/pkg/store/store.go) has all the SQL, on `pgx`. The engine only knows the interface
`engine.WorldStore`. There are two tables:

| Table | Columns |
|---|---|
| `server` | One row: `version` of the tables, and `number` of the server that has the database |
| `worlds` | `code` (key), `revision`, `document`. Without a document the world is deleted. The row goes at the next start of a server |

`Open()` waits up to 30 s for the database. In one transaction it brings the tables up to date with `migrations`,
which only grow at their end, and takes the database over. The tables are of version 2. They are the same as in version 1,
whose servers cannot read a world with accounts. It refuses tables of a newer version, and the server then does not start.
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
