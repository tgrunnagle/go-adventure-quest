# Game objects

> **Covers**: The game object classes, and each object.
>
> **Code**: [`frontend/public/game_objects/`](../../../frontend/public/game_objects/)
>
> **Related**: [Game engine and state](engine.md), [Effects, kill feed and
> sounds](effects.md), [The quest](../backend/quest.md)

## GameObject Classes ([game_objects/](../../../frontend/public/game_objects/))

Base class hierarchy with dual state management:

```
GameObject                        # Server/client state separation
└── GameObjectWithPosition        # Drawn position and direction
    ├── HeroGameObject, EnemyGameObject  # Actors: figure, weapon, health bar
    ├── CheckpointGameObject      # A fire
    ├── PassageGameObject         # A passage to another zone
    ├── GateGameObject            # A gate and its lever
    ├── BoltGameObject            # What archers, bows and spells shoot
    ├── ItemGameObject            # A weapon on the ground
    ├── NpcGameObject             # Somebody who stands on the map and talks
    └── BlockGameObject           # Static polygon, drawn by BlockLayer and Walls
```

**State management pattern** ([GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- `serverState` - Authoritative state from server
- `clientState` - Local predictions and UI state (initialized via `defaultClientState()`)
- `setServerState()` - Updates server state, and the time it arrived
- `setClientState()` - Updates client state
- `changeSounds()`, `soundPlayerId()` - The sounds of a change of server state, and the player who
  causes them (see [Sounds](effects.md#sounds-soundsjs))
- `describe()` - The name and colour the kill feed shows for the object, null unless it is an
  actor
- `animate(timestamp, simMs)` - Brings what it shows up to a time of the page and the sim time that
  shows then, before anything is drawn (see [Clips](#clips-animationjs))
- `place(timestamp)` - Where on the ground it is drawn, by which `drawWorld()` sorts what stands
- `bodyBox(timestamp)` - What it takes up on the screen, so that [walls](rendering.md#walls-wallsjs) in front of it get see-through and the mouse can be on it, or null
- `isAimedAt` - Whether the mouse, while it is on the `bodyBox()`, [aims](input.md#aim-aimjs) at where the object stands: a living enemy
- `isFollowed`, `drawHud()` - Whether a spectator's camera follows the object, and what its own player
  sees of it over the world
- `renderGround(ctx, timestamp, viewer, isLocked)`, `render(ctx, timestamp, viewer)`,
  `renderOver(ctx, timestamp, viewer, gamePxPerOverlayPx)` - Draw what of it lies flat on the ground, what stands there, and what is over
  everything (`isLocked` says whether the object is the [locked target](input.md#aim-aimjs) of the player), each where `project()` ([Camera](engine.md#camera-camerajs)) puts its place. A name is in the last part, with
  `drawAtScale()` and `drawLabel()` at the [overlay scale](engine.md#camera-camerajs), so that it stays readable
- `parts(timestamp)` - What of it stands on the ground, as `{ depth, box, render }` for each part that `drawWorld()` sorts by itself: one for
  most objects, with the `bodyBox()` and `render()` of the object, and more for a gate
- `isBlock` - Whether `BlockLayer` and `Walls` draw the object, with the room
- `wall` - The corners of the wall that the object is now, or null: a block, and a gate while it is closed. The
  [prediction](prediction.md) stops the hero at these, and the [zone map](react-app.md#zone-map) shows them (`GameStateManager.wallPolygons()`)

**Drawn position** (`interpPosition()` in [GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- The hero of this page's player is where its inputs lead: `HeroGameObject` overrides this with the [prediction](prediction.md). All
  other objects, and all a spectator sees, are drawn from the last update:
- Each server update snaps the drawn position to the server's
- Until the next update, the position is extrapolated by `dx`,`dy` from when the update arrived
- Returns `{predictedX, predictedY}` for rendering

**Drawn direction** (`interpDirection()` in [GameObject.js](../../../frontend/public/game_objects/GameObject.js)):
- Current player uses client-side direction (immediate mouse and controller response)
- Other players take the server's `dir` at once, which `wrapAngle()` (Aim.js) wraps into [-π, π]
  in constant time, since the server accepts any finite direction
- An update without a `dir` keeps the last direction
- Bolts do not use it: they point along the exact `dir` last received

## Renderers ([registry.js](../../../frontend/public/game_objects/registry.js))

`RENDERERS` maps each `objectType` the server sends to the class that holds and draws it.
`GameStateManager` looks classes up in it, or in the map its constructor gets, and otherwise uses
only what `GameObject` defines. So a new type of object needs a class and an entry in `RENDERERS`. An
object of a type that is not in it is logged and skipped.

`object_created` and `object_destroyed` call `onCreateAnimation()` and `onDestroyAnimation()` of the object,
which may return an animation. No class of the quest does.

## Clips ([Animation.js](../../../frontend/public/Animation.js))

A [clip](../README.md#glossary) takes as long as what it shows. Each actor has an `Animation`, which says how far its clip is and draws
nothing. `GameStateManager.render()` calls `animate()` of every object once for each frame, before it draws.

**Progress** in a [part](../README.md#glossary) is `1 - (endMs - now) / partMs`, from 0 to 1 (`run()`). `now` is the sim time that the page shows, or for
the own hero the time of the page, as both numbers then come from the [prediction](prediction.md#the-numbers) (`clock()`). Progress never goes back within a part, and a part whose
end has come holds its last frame until the state, or the prediction, says what is next. So the blow shows when the wind-up is left, and never before.
Without `partMs`, or before the first sim time, a clip runs on by the time of the page from the first frame that showed the part, with the
length that is known or a default one. Parts without a length, the strike of a charge and a stagger, have no progress: they are loops with a time of their own that end with the state. In a charge the two frames of the legs
show for `CHARGE_STEP_MS` (160 ms) each, at any speed.

| Clip | At a progress |
|---|---|
| Wind-up | A weapon that sweeps goes up, fast at first (`raisedShare()`). A bow is fully drawn from 80% on (`isFullyDrawn()`). What a spell makes in front of its caster grows |
| Recovery | The blade crosses its arc in the first 30%, and comes back to rest in the others (`sweepAt()`). The rings of a taunt and of a nova fade |
| Roll | The ball turns once, and then the crouch lasts for `recover` |

Those are the angles of the flat weapons of enemies. A hero shows a frame of a [clip in poses](figures.md#clips) for the same progress (`HeroGameObject.pictureAt()`).

**A walk** goes by the way and not by time (`walk()`): the two frames of a step of an enemy show for 28 px each and the eight of a hero (`walkFrame()`) for 7 px, so one cycle is 56 px on the ground (`WALK_CYCLE_PX`) at any speed.
It runs backwards for an actor that walks more than 90° away from where it looks, and begins anew after a stand.

## Individual Game Objects

| Class | File | Purpose |
|-------|------|---------|
| **HeroGameObject**, **EnemyGameObject** | [ActorGameObject.js](../../../frontend/public/game_objects/ActorGameObject.js) | An actor of [the quest](../backend/quest.md), a figure that stands on its place, looks to one of eight sides and walks (see How an actor turns and [Clips](#clips-animationjs)), with its weapon and a health bar. A hero is drawn in [poses](figures.md). The weapon of a hero is the one of its `wpn` (see Weapons of heroes below). The club, the axe or the mace of an enemy goes back in the wind-up (`sw`), crosses the arc once the blow falls, and comes back (`weaponAngle()` in Weapons.js). See Lengths and arcs below. It flashes when it is hit. A faint oval shadow on the ground shows its [footprint](../README.md#glossary), also in a roll (`renderGround()`). A dead one is not drawn, and has no shadow. While it attacks, rolls or is staggered it does not turn. The player's own is drawn in the pose that the page [predicts](prediction.md) (`shown`), others in that of `serverState`. A hero is tinted by its player's colour (`playerColor()` in PlayerColor.js, a hue from the player's ID) and has its name above; `drawHud()` shows its player its level with a bar for the way to the next, its health, its stamina and its mana as bars, its kills, the name of its weapon and "You died" at the bottom left. The kinds of enemies are below. |
| **BoltGameObject** | [BoltGameObject.js](../../../frontend/public/game_objects/BoltGameObject.js) | A bolt, in order with the actors and walls, as high over the ground as its `z` says, or `BODY_HEIGHT_PX` (18) without one, turned to its `dir` on the screen with its tip at the front of the circle that hits. It is as large as its `rad` says and as long as the projection shows its way (`projectedLength()`), and so is its shadow on the ground, straight below it. That of Heavy Shot, with a larger `rad`, has a larger picture (`heavyBolt`), and that of a spell, by its `atk`, one of fire, ice or lightning (`SPELL_LOOKS`). A plain circle until the quest sheet loads. |
| **ItemGameObject** | [ItemGameObject.js](../../../frontend/public/game_objects/ItemGameObject.js) | An [item](../backend/items.md) that floats a little over the ground, over its shadow. One that a hero holds (`own`) is not drawn. `GameStateManager` calls `drawPrompt()` of the one that the player would pick up (`itemInReach()` in Inventory.js), which writes its name and the key below it: E, or Y while the player aims with a controller. |
| **CheckpointGameObject** | [CheckpointGameObject.js](../../../frontend/public/game_objects/CheckpointGameObject.js) | A fire. It burns for the player whose hero comes back there (`cp`), and is out for others. `drawPrompt()` writes [the prompt](travel-window.md#the-prompt). |
| **PassageGameObject** | [PassageGameObject.js](../../../frontend/public/game_objects/PassageGameObject.js) | A [passage](../backend/zones.md#passages) to another zone: a light on the ground that pulses, as wide as the place where a hero goes through (`PASSAGE_RADIUS_PX`), between two posts, with the name of the zone over it. It is drawn with plain shapes, without a sprite. The light lies on the ground below the actors, and the posts stand there, in order with the actors and walls. |
| **GateGameObject** | [GateGameObject.js](../../../frontend/public/game_objects/GateGameObject.js) | A [gate](../backend/zones.md#gates) and its lever, in plain shapes. Closed it has light bars, `GATE_HEIGHT_PX` (44) high, over a shade on the ground, and the lever leans to the left with a red knob. Open only its two posts are left, and the lever leans to the right with a green one. One that opens as a boss falls has no lever, and none is drawn. A hero can be in front of one end of a gate and behind the other, so each 20 px of the bars, each post and the lever are a part of their own (`parts()`). Walls in front of the lever get see-through. |
| **NpcGameObject** | [NpcGameObject.js](../../../frontend/public/game_objects/NpcGameObject.js) | An [NPC](../backend/npcs.md): the frame of `quest.png` that its `look` names, over a shadow, or a plain circle until that loads and for a look that the client does not know. Each has one picture and does not turn. That of the hanged man has his gallows. `drawPrompt()` writes the name and the key of [the prompt](talk-window.md#the-prompt). |
| **BlockGameObject** | [BlockGameObject.js](../../../frontend/public/game_objects/BlockGameObject.js) | Static polygon from a points array. Draws nothing by itself: `BlockLayer` draws its shadow, and `Walls` the wall. No animations. |

**How an actor turns.** `facingOf()` gives which of the eight `FACINGS`, each 45° of the ground around, is the nearest to the actor's
`dir`: for an enemy a [picture](rendering.md#sprites-spritesjs), mirrored or not, and for a hero one of the 8 directions of a clip. East is down to the right on the screen. The actor
keeps the one it shows until its direction is 5° past the middle to the next (`FACING_HOLD_RAD`), so that its picture does not flicker
while the aim trembles there. The weapon of an enemy points along the exact direction, and is behind the body while the enemy looks away from
the viewer, in the three directions whose pose begins with `Up`. That of a hero is in its hands, [partly behind it](figures.md#layers), and the clips of a strike, a shot and Bash
have 16 directions and show the nearest one at once.

**Texts in the world**, the name over a hero and those at items and passages, are light with a dark outline
(`drawOutlinedText()` in GameObject.js, `WORLD_TEXT_*`), so that they can be read over the ground, walls and fires.

**Kinds of enemies.** `ENEMY_LOOKS` in ActorGameObject.js has the look of each `kind` that the server
sends: its sprite, colour, weapon, the sound of its blow and, if it can guard, its shield. An unknown kind looks like a skeleton. Each
shows its wind-up from the first moments:

| Kind | Weapon | In the wind-up |
|------|--------|----------------|
| `skeleton` | Bone club | Raises the club to one side |
| `archer` | Bow | Points the bow where it will shoot and draws it |
| `brute` | Maul | Lowers its head (`bruteLow`) and holds the maul back, and stays so in the charge (`sw` is `strike`) |
| `marauder` | Axe | Raises the axe to one side |
| `hunter` | Bow of its own, violet as its hood | As the archer. Its bolts look like the archer's |
| `shieldbearer` | Mace, and a shield | Lets its shield down and raises the mace to one side |
| `warden` | Glaive | For a sweep raises the glaive to one side, upright. For a charge bends forward (`wardenLow`) and points the glaive ahead, and stays so in the charge |

**The boss.** An enemy whose state has `atk` is a [boss](../backend/boss.md) (`isBoss`), and `atk` says which of its attacks it does. While
it fights (`eng`), `drawBossBar()` shows its name, its health in numbers and a bar at the middle of the lower edge of the window, above the goal
(at most `HUD_BOSS_WIDTH_PX`, 420), also when it is off the screen. `drawOverlay()` calls it for every object that has one. The server
sends the boss to each hero in its hall, wherever it is there.

**Rolls.** While `act` is `roll`, a hero is a ball without a weapon that turns once in eight frames, in the direction where it goes (the clip `roll`). In `recover` it crouches
(`crouch`). The rules are in [Stamina, the dodge roll and the guard](../backend/defence.md).

**The shield** of a shieldbearer is in front of it (the frame `shield`), turned to where it looks, exactly while `act` is
`guard`, and at its side (`shieldDown`) otherwise, so also in an attack and a stagger (`EnemyGameObject.drawWeapon()`).

**Guard and stagger.** While `act` is `guard`, a hero holds its weapon across (the clip `guard`), behind an arc (the frame `guard`), and
its own player still turns it at once. While `act` is `stagger`, two frames of stars (`stars0`, `stars1`, each for
`ACTOR_STAGGER_FRAME_MS`, 150 ms) circle over the head of a hero or an enemy (`drawStars()`).

**The level** of the player's hero is at the top of the HUD: "Level" with `lvl`, and below it a thin bar
(`HUD_XP_BAR_HEIGHT_PX`) that shows the way to the next level (`levelShare()` in
[Progression.js](../../../frontend/public/Progression.js), from `xp`). It is empty where a level begins, and full at the last
level. Progression.js has a copy of the server's `progression.json`, which a unit test compares. The
[rules](../backend/progression.md) are the server's.

**The active skills** are in a bar to the right of the numbers of the HUD (`drawSkills()`), the hero's four [slots](../backend/progression.md#slots) with the keys 1 to 4 (`skillSlots()` in Progression.js, from `bar`). A slot
has the name of its [skill](../backend/progression.md#active-skills), and in its cooldown the seconds that are left, rounded up, from `cd` and the
sim time that the page shows. Behind the texts a shade sinks as the cooldown runs down, and when it is over the slot flashes once, for
`HUD_SKILL_READY_MS` (200 ms). `Cooldowns` in Progression.js keeps the length that `times` had when `cd` got its new end, so a point that is moved meanwhile does not make the
shade jump; after a rejoin it takes the one of then, and the shade is never more than full. The slot is dimmed when it is empty, in the cooldown, with a weapon that the skill does not work with, and without stamina, or, for a [spell](../backend/spells.md#spells), without the mana for it.

**The stamina bar** is below that of the health in the HUD, `st` of `mst`. Its background flashes for
`HUD_BAR_FLASH_MS` (300 ms) when the player presses an attack, a skill, a roll or the guard with `st` at 0
(`Game.warnWithoutStamina()`, `flashStamina()`).

**The mana bar**, blue, is below that, `mp` of `mmp`. It flashes in the same way when the player presses a spell that costs more than `mp` (`Game.warnWithoutCost()`, `flashMana()`).

**Weapons of heroes.** `WEAPONS` in [Weapons.js](../../../frontend/public/Weapons.js) has what the client
knows of each weapon by its ID: the name, range of damage and attack set that the page shows, its sprite on the
ground, the reach and arc of its sweep or the range of its bolts, its [layer](figures.md#layers) in the hands of a hero, the clips in which that stands, walks and strikes with it, and the sound of its attack. A unit test
compares the first three, the sweep and the range with the server's `items.json`. An unknown weapon looks like a sword and is called
by its ID.

**Active skills.** While `atk` names a skill, `SKILL_LOOKS` in Weapons.js gives the [clip](figures.md#clips) of a skill, and the sound of its blow. Without one, or if there are no pictures of the weapon in it, the hero shows the strike of its weapon:

| Skill | Look |
|---|---|
| `bash` | A blow with both hands from over the head, over the arc of the weapon in hand |
| `whirl` | The hero turns once with its blade |
| `heavy` | As a strike, but more slowly. Its bolt is larger |
| `volley` | As a strike. Three bolts leave the bow |
| `challenge` | The weapon, of either kind, is raised high (`raise`) |
| `firebolt`, `fireball` | The hero holds its weapon, of either kind, up before it and points it ahead (the clip `cast`), and a flame (the frame that `cast` names) grows in front of it in the wind-up (`drawCast()`) |
| `icebolt`, `lightning`, `chain` | As those, with a shard of ice or a zigzag of lightning in place of the flame. In `chain` the weapon is raised (`raise`) |
| `nova` | The weapon, of either kind, is raised high (`raise`), and a [ring of ice](effects.md#ice-and-lightning-novaeffectsjs-chaineffectsjs) shows the reach. The blade strikes nobody |

**A taunt.** While a hero uses [Challenge](../backend/progression.md#challenge), a ring on the ground shows how far it reaches (`HeroGameObject.renderGround()`,
`tauntRadiusOf()`): faint in the wind-up, then bright, and it fades within the recovery. Each enemy that an event
`actor_taunted` names has a "!" over its health bar for `ENEMY_TAUNTED_MS`, 1 s (`markTaunted()`).

**The ring of a lock.** The [locked target](input.md#aim-aimjs) of this page's player has a ring on the ground around its footprint,
`LOCK_RING_GAP_PX` (6) wider, light with a dark outline (`ActorGameObject.drawLockRing()`). It is drawn with the shadow, so under all
that stands, and no other page shows it. A lock that changes in a hit-pause has the held picture drawn anew.

**A slow enemy** (`slow` is not 0, see [Slows](../backend/spells.md#slows)) is bluish: its figure is drawn once more over itself, all in `ACTOR_SLOW_COLOR` and half
opaque (`isSlow`, and `fill` of `Sprites.draw()`). Its weapon keeps its colours.

**Lengths and arcs of weapons.** A blade that crosses has its tip at the end of its reach, the radius of the actor and `reachPx`, and crosses exactly the arc in which it hits. That
of a hero is [rendered so](figures.md#clips). In Whirl it is as long as in a strike, also if Strength makes that reach farther. A weapon of an enemy, and the gap between it and the middle of its actor, are as long as the projection shows
that way on the ground (`projectedLength()` in [Camera.js](../../../frontend/public/Camera.js)), and as thick in every direction (`ActorGameObject.drawWeapon()`).
One that sweeps has a `sweep` with `reachPx` and `halfArcRad`, in its entry of `WEAPONS` or that of its enemy in `ENEMY_LOOKS`:
the sprite of an enemy's is stretched so that its tip is there. The frame of such a weapon in `Sprites.js` has to end at its tip. The numbers repeat the
server's `items.json` and `kinds.json`, which a unit test compares. The blade of a hero in Bash and Whirl has the reach of its weapon in `WEAPONS` too, and in Bash its half arc,
whatever `progression.json` says about the skill. The test fails if the server's Bash goes farther or wider than the picture. Bows and the maul
do not hit, and have the length of their sprite on the ground. The arc of a guard and a shield cover
an angle and have no reach, so they are as large in every direction.

A new kind of enemy needs an entry in `ENEMY_LOOKS`, with the reach and the arc of its sweep if it has one, a model in `FIGURES` (`scripts/figures.js`) and a row of frames in `Sprites.js`.
