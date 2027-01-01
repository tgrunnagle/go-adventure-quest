# NPCs and conversations

> **Covers**: The NPCs of the maps, their files, what is refused when those are read, when a conversation begins and ends,
> the actions for it, state keys.
>
> **Code**: [`backend/pkg/quest/npcs.go`](../../../backend/pkg/quest/npcs.go),
> [`backend/pkg/quest/npcs/`](../../../backend/pkg/quest/npcs/)
>
> **Related**: [The quest](quest.md), [Maps](maps.md), [WebSocket protocol](websocket.md), [The talk window of the
> client](../frontend/talk-window.md), [Input and aim](../frontend/input.md), [Game objects of the client](../frontend/objects.md)

An **NPC** is somebody on a map who talks. It is an `NPC`, an object of the type `npc`, and no [actor](quest.md#actors): nothing
harms, targets, pushes or stops at it, and it never moves. `newRules()` puts those of the map in the room (`placeNPCs()`). A
[training room](training-step.md#training-mode), which every stepped room is, has none.

A **conversation** is one hero's own walk through the lines of an NPC. It changes nothing but that, and nothing remembers
it: the next one begins at the start again. Several heroes can talk to one NPC at once, each at a line of its own.

## The files

`npcs/<map>.json` has the NPCs of a map, as a list. The files are embedded in the binary.

| Key | Meaning |
|-----|---------|
| `id` | What the [ID of the object](#state) has of it |
| `name` | The name that players see |
| `look` | The picture that the client draws: the name of one of the `FRAMES` in [Sprites.js](../../../frontend/public/Sprites.js) |
| `cell` | The cell of the layout where it stands, `x` and `y` |
| `starts` | The lines with which a conversation can begin. The first one does |
| `lines` | Each has an `id`, a `text` and up to 4 `choices`. A choice has a `text`, and in `to` the line that it leads to. Without `to` it ends the conversation |

```json
{"id": "hello", "text": "Mind the hole. It's taken.", "choices": [{"text": "Who is it for?", "to": "aldous"}, {"text": "Goodbye."}]}
```

`parseNPCs()` reads a file, and the server does not start with one that has a fault. The error names the map and the NPC.
It refuses:

- a start or a `to` that names no line, and a line to which nothing leads from a start
- a text of a line that is empty or has more than 240 characters, and one of a choice that is empty or has more than 80
- more than 4 choices, or a line that is more than 1 kB with its choices as [`talk`](#state)
- two NPCs of a map, or two lines of an NPC, with the same ID
- a cell in a block or outside the map
- an NPC without an ID, a name, a look or a start, and a key that the files do not have

The NPCs of the game:

| NPC | Map | Where |
|-----|-----|-------|
| Maren, who keeps the fire | `vale` | Beside the first fire |
| Tobb, the gravedigger | `vale` | In the north of the camp |
| The Hanged Man | `moor` | At the eastern edge, on the way north to the Crypt |

`TestShippedNPCs` checks that a hero can walk up to each of them, and that no enemy at home sees one who talks there.

## The actions

Only heroes talk. For an enemy both actions are invalid.

| Action | Does |
|--------|------|
| `{"type": "talk", "target": <ID of an NPC>}` | Begins a conversation with the next tick, at the first line, also if the hero is in one already |
| `{"type": "talk"}` | Ends the conversation |
| `{"type": "choose", "target": <ID of a choice>}` | Goes on to the line of the choice, or ends the conversation |

A conversation begins only for a living hero within 60 px (`TalkPx`) of the NPC, without a wall or a closed gate between the
two. Otherwise the action does nothing, as one with an ID that there is not. A choice has an effect only if it belongs to the line that the hero has: its ID names
the line, so the second press of a key that comes late does not answer the next one (`Actor.answer()`).

The game goes on meanwhile, and the hero can walk and fight. The conversation ends by itself in the tick in which the hero
is more than 90 px (`TalkEndPx`) away from the NPC, is harmed or dies, and when it goes to another zone or leaves. A blow that
costs no health, such as a parried one, does not end it. `rules.converse()` checks the distances after the hero has walked.

## State

An NPC has these state keys, which never change:

| Key | Meaning |
|-----|---------|
| `id` | `npc-<id>`, and on a map with an [`id_prefix`](maps.md#ids-that-worlds-keep) `npc-<prefix>-<id>` |
| `x`, `y` | The middle of its cell |
| `name`, `look` | As in the file |

A hero has the key `talk`: `""`, or the line of its conversation as a text with JSON, at most 1 kB. It is a text because the rules
compare states to find out what has changed.

```json
{"npc": "npc-tobb", "text": "Mind the hole. It's taken.", "choices": [{"id": "npc-tobb.hello.1", "text": "Who is it for?"}, {"id": "npc-tobb.hello.2", "text": "Goodbye."}]}
```

The ID of a choice is that of the NPC, the line and the number of the choice. As every state of a hero, `talk` goes to all
players who see it. Only the page of its own player shows it. It is not saved with the world.
