# NPCs and conversations

> **Covers**: The NPCs of the maps, their files, what is refused when those are read, the side stories, the facts that heroes keep and
> what depends on them, rewards, when a conversation begins and ends, the actions for it, state keys.
>
> **Code**: [`backend/pkg/quest/npcs.go`](../../../backend/pkg/quest/npcs.go),
> [`backend/pkg/quest/npcs/`](../../../backend/pkg/quest/npcs/)
>
> **Related**: [The quest](quest.md), [Maps](maps.md), [Worlds](worlds.md), [Items](items.md), [WebSocket protocol](websocket.md), [The talk window of the
> client](../frontend/talk-window.md), [Input and aim](../frontend/input.md), [Game objects of the client](../frontend/objects.md)

An **NPC** is somebody on a map who talks. It is an `NPC`, an object of the type `npc`, and no [actor](quest.md#actors): nothing
harms, targets, pushes or stops at it, and it never moves. Something to look at, such as the broken cart, is an NPC too, whose lines
describe it. `newRules()` puts those of the map in the room (`placeNPCs()`). A
[training room](training-step.md#training-mode), which every stepped room is, has none.

A **conversation** is one hero's own walk through the lines of an NPC. Where it is is not saved, but a choice
can note a [fact](#facts-and-conditions) about the hero, on which later lines depend, and give a [reward](#rewards). Several heroes can talk to one NPC
at once, each at a line of its own.

## The files

`npcs/<map>.json` has the NPCs of a map, as a list. The files are embedded in the binary.

| Key | Meaning |
|-----|---------|
| `id` | What the [ID of the object](#state) has of it |
| `name` | The name that players see |
| `look` | The picture that the client draws: the name of one of the `FRAMES` in [Sprites.js](../../../frontend/public/Sprites.js) |
| `cell` | The cell of the layout where it stands, `x` and `y` |
| `starts` | The lines with which a conversation can begin: each has a `line`, and maybe `if`, a list of [conditions](#facts-and-conditions). The first one whose conditions all hold does |
| `lines` | Each has an `id`, a `text` and up to 4 `choices` |

A choice has:

| Key | Meaning |
|-----|---------|
| `text` | What the player can say |
| `to` | The line that it leads to. Without it the choice ends the conversation |
| `if` | A list of conditions. The choice is offered only if all hold |
| `note` | The fact that the hero has from then on |
| `reward` | What the hero gets with the fact: `xp`, `weapon` or both |

```json
{"id": "hello", "text": "Mind the hole. It's taken.", "choices": [{"text": "Who is it for?", "to": "aldous"}, {"text": "Goodbye."}]}
```

`readNPCs()` reads the files, each with `parseNPCs()`, and the server does not start with one that has a fault. The error names the map and
the NPC. `parseNPCs()` refuses:

- a last start with a condition, as then an NPC could have nothing to say
- a condition without exactly one of the four keys, or about a boss that there is not
- a reward without a `note` or a `to`, with neither `xp` nor `weapon`, with less than 1 experience, or with a weapon that is no [item](items.md)
- a start or a `to` that names no line, and a line to which nothing leads from a start
- a text of a line that is empty or has more than 240 characters, and one of a choice that is empty or has more than 80
- more than 4 choices, or a line that is more than 1 kB with all its choices and the largest reward that leads to it as [`talk`](#state)
- two NPCs of a map, or two lines of an NPC, with the same ID
- a cell in a block or outside the map
- an NPC without an ID, a name, a look or a start, and a key that the files do not have

Once it has all files, `readNPCs()` also refuses a condition about a fact that no choice of any map notes (`checkFacts()`).

The NPCs of the game:

| NPC | Map | Where |
|-----|-----|-------|
| Maren, who keeps the fire | `vale` | Beside the first fire |
| Tobb, the gravedigger | `vale` | In the north of the camp |
| Ilse, the smith | `vale` | In the south-west of the camp |
| Pell, a child who plays hide and seek | `vale` | In the north-west corner of the camp |
| Dace, a hero who gave up | `vale` | Beside the first fire, north of it |
| A Wooden Horse | `vale` | In a dead end at the northern edge, east of the camp |
| The Hanged Man | `moor` | At the eastern edge, on the way north to the Crypt |
| The Peddler with No Cart | `moor` | South of the start, at the eastern edge |
| A Broken Cart | `moor` | In a dead end between blocks, south of the Peddler |
| A Rag Doll | `moor` | In a dead end at the southern edge, left of the middle |
| Sir Aldous | `crypt` | Below the second fire, outside the hall of the Warden |
| A Tin Whistle | `crypt` | In the north-west corner, behind a shelf of blocks |
| A Worn Inscription | `crypt` | At the western wall of the hall with the longsword, in the south |

`TestShippedNPCs` checks that a hero can walk up to each of them, and that no enemy at home sees one who talks there.
`TestShippedNPCs_ThingsOffTheWay` checks that the horse, the doll, the whistle and the inscription are at least 200 px off the shortest ways between
the passages and fires of their map: to find them one has to look.

## The side stories

Each goes by [facts](#facts-and-conditions) alone: a hero can find a thing, or read the inscription, before it has talked to whoever asks for it, and the
things in any order. Only the telling comes after. `TestShippedStories` walks all orders of the last two.

| Story | Steps | Facts |
|-------|-------|-------|
| The cart of the Peddler | Find the cart, tell him | `peddler-met`, `cart-found`, `cart-told` |
| Hide and seek | Pell has hidden the horse, the doll and the whistle, and gives a riddle for each. Look at all three, tell Pell | `pell-met`, `pell-vale`, `pell-moor`, `pell-crypt`, `pell-done` |
| The stone without a name | Tobb has a headstone that he cannot place. Read the inscription, tell him the name | `name-read`, `name-told` |

Pell greets a hero by what it has found, also one that it has not met, and has a riddle only for what is left. Tobb greets one who has read the
name by that.

## Facts and conditions

A **fact** is a name that a choice notes about the hero who makes it, such as `maren-met`. A hero has it until a
[reset](items.md#death-leaving-and-reset): after an exit, in every zone, and with the [world](worlds.md#what-is-saved) after a restart. Each hero has its own, and no message has them.

A **condition** has one key:

| Key | Holds if |
|-----|----------|
| `fact` | The hero has the fact |
| `notFact` | It does not |
| `fallen` | The [boss](boss.md) of this kind has fallen in the world, in whichever zone, as for the [main quest](main-quest.md) |
| `notFallen` | It has not |

```json
"starts": [{"line": "fallen", "if": [{"fallen": "warden"}]}, {"line": "again", "if": [{"fact": "maren-met"}]}, {"line": "hello"}]
```

What a hero is offered is settled when it gets the line. A condition may no longer hold as it chooses: then the choice does nothing, and
the hero gets the same line anew with what is offered now (`rules.goOn()`).

The facts of the game are `maren-met`, `hanged-man-met`, `ilse-truth` or `ilse-lie` (what the hero told Ilse of her father, the Warden), `dace-met`, `aldous-met`, `aldous-told` (that the hero has answered him after the fall of the Warden), and
those of the [side stories](#the-side-stories).

## Rewards

A **reward** is what a choice gives the hero along with its fact: experience, a weapon, or both (`rules.note()`). A hero that has the fact gets
nothing, so each gets it once. The weapon is a new [item](items.md#items) in its inventory, and is not equipped. At level 20 there is no more [experience](progression.md#who-gets-it), but the weapon still
comes. Only the hero that chooses gets anything.

| Choice | Reward |
|--------|--------|
| The first talk with the Peddler | 20 experience |
| To tell him of his cart, after having looked at it | 150 experience and a longsword |
| To tell Ilse of her father, after he has fallen, whether true or not | 150 experience |
| To find the horse, the doll or the whistle | 20 experience each |
| To tell Pell, after having found all three | 150 experience |
| To tell Tobb the name of the inscription | 150 experience |

## The actions

Only heroes talk. For an enemy both actions are invalid.

| Action | Does |
|--------|------|
| `{"type": "talk", "target": <ID of an NPC>}` | Begins a conversation with the next tick, at the start whose conditions hold, also if the hero is in one already |
| `{"type": "talk"}` | Ends the conversation with the next tick |
| `{"type": "choose", "target": <ID of a choice>}` | With the next tick, notes the fact of the choice, gives its reward, and goes on to its line or ends the conversation |

A conversation begins only for a living hero within 60 px (`TalkPx`) of the NPC, without a wall or a closed gate between the
two. Otherwise the action does nothing, as one with an ID that there is not. A choice has an effect only if it belongs to the line that the hero has: its ID names
the line, so the second press of a key that comes late does not answer the next one (`Actor.answer()`). Of several choices in a
tick the first counts. Fact and reward come in one tick, so a saved world has both or neither. Who chooses and leaves in the same tick has them too.

The game goes on meanwhile, and the hero can walk and fight. The conversation ends by itself in the tick in which the hero
is more than 90 px (`TalkEndPx`) away from the NPC, is harmed or dies, and when it [travels](zones.md#travel), goes to another zone or leaves. A blow that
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

The ID of a choice is that of the NPC, the line and the number of the choice in the file, so there are gaps where one is not offered. The line
after a reward also has `got`, what the hero really got, such as `{"xp": 150, "weapon": "longsword"}`, without what it did not get. As every state of a hero, `talk` goes to all
players who see it. Only the page of its own player shows it. It is not saved with the world, but the [facts](#facts-and-conditions) are.
