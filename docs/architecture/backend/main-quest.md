# The main quest

> **Covers**: The chapters of the main quest, the goal that a hero has, the last words of a boss, and how every zone of a world
> knows which bosses have fallen.
>
> **Code**: [`backend/pkg/quest/story.go`](../../../backend/pkg/quest/story.go),
> [`story.json`](../../../backend/pkg/quest/story.json),
> [`backend/pkg/engine/server/world.go`](../../../backend/pkg/engine/server/world.go)
>
> **Related**: [The boss](boss.md), [Gates](zones.md#gates), [Worlds](worlds.md), [What the page shows of
> it](../frontend/effects.md#the-main-quest-storyjs)

The main quest is the same in every world: a list of **chapters**, each of which ends as its boss falls.

## The file

`story.json` has the `chapters` in order, and the goal `after` the last one. A chapter has:

| Key | Content |
|---|---|
| `boss` | The ID of a kind with a [boss](boss.md), such as `warden` |
| `goal` | What the page shows until that one has fallen |
| `lastWords` | What it says as it falls |

There are two chapters, that of the Warden in the Crypt and that of Mother Osk in the Drowned Parish.

`parseStory()` refuses a boss that does not exist or that two chapters have, a text that is missing and a key that it does not know.
The server does not start with such a file.

## Who has fallen

A boss has **fallen** once it has died at least once in the life of the world, also if it is back. The only record of that is
`bossesLeft` in what the zone of the boss [saves](worlds.md#what-is-saved), so the main quest adds nothing to the format, and it also
counts in worlds from before there was a main quest.

`Room.SavedZones()` gives the rules what all zones of their world last saved, from the memory of the `world`, also of zones
that were not saved in the database. Its number, `zonesRevision`, grows each time that a zone saves something else, and not with the
heroes. `readFallen()` asks at the start of each tick and as a player joins, and reads the documents only if that number has changed. So every zone knows of
a boss that fell in another one in the next tick after the zone of the boss has saved. `hasFallen()` looks at both, its own `bossesLeft` and those.

## The goal

`story.goal()` gives the goal of the first chapter whose boss has not fallen, in the order of the file, or `after`. Each hero has it in its state as
`goal`, in every zone. In a training room there is none.

## The last words

As a boss falls for the first time, `bury()` raises `actor_spoke` after its `actor_died`, with the `objectID` of the boss and the `text`. It names no
place, so everybody in the zone gets it. A boss that falls again says nothing, nor does one in a training room.

## Another chapter

Add it to `story.json`, with its [boss](boss.md#another-boss) on a map that passages lead to. A [gate](maps.md#gates) can open as that one falls.
Its goal shows once the bosses of all chapters
before it have fallen, and so at once in a world that has passed them, also if bosses of later chapters have fallen there.

## Tests

[story_test.go](../../../backend/pkg/quest/story_test.go) has the goal, the last words and the checks of the file,
`TestStory_FallenInEveryZone` and `TestWorld_Fallen*` ([story_test.go](../../../backend/pkg/engine/server/story_test.go)) the zones of a world, a restart and
worlds from before, and `boss.spec.js` the page.
