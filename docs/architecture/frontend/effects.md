# Effects, kill feed, main quest and sounds

> **Covers**: Kill effects, the effects of a guard, explosions, the ring and the path of two spells, the kill feed, what the main quest says and sounds.
>
> **Code**: in `frontend/public/`:
> [`ActorGameObject.js`](../../../frontend/public/game_objects/ActorGameObject.js),
> [`DefenceEffects.js`](../../../frontend/public/DefenceEffects.js),
> [`ChainEffects.js`](../../../frontend/public/ChainEffects.js),
> [`NovaEffects.js`](../../../frontend/public/NovaEffects.js),
> [`ExplosionEffects.js`](../../../frontend/public/ExplosionEffects.js),
> [`KillEffects.js`](../../../frontend/public/KillEffects.js),
> [`KillFeed.js`](../../../frontend/public/KillFeed.js),
> [`Story.js`](../../../frontend/public/Story.js),
> [`Sounds.js`](../../../frontend/public/Sounds.js)
>
> **Related**: [Game objects](objects.md), [Rendering: sprites, blocks and render
> order](rendering.md)

## Kill effects ([KillEffects.js](../../../frontend/public/KillEffects.js))

An `actor_died` event makes a kill felt. The body is gone at once:

- **Particles.** `createBurstAnimation()` throws 12 squares in the victim's colour from the middle of its body, over the event's
  position. They fall and are gone after `KILL_PARTICLE_TIME_SEC` (0.6 s).
- **Shake.** Only if the current player is among the killers or is the victim. `Impact.shakeOffset()` moves the world by at most `SHAKE_MAX_PX` (6 px), fading to
  nothing in `SHAKE_TIME_SEC` (0.25 s). Another kill restarts it and does not add to it. Only what
  `drawWorld()` draws moves, the names above the players included. The overlays and the reticle
  stay, and the aim is computed without it. The dark colour of what is past the map is first filled over
  the whole canvas, so the moved world leaves no earlier frame at the edges.
- **Hit-pause.** A few frames held still at a kill, for `HIT_PAUSE_MS` (60 ms), with the shake. `renderWorld()` draws the world once to an offscreen canvas,
  on the first frame after the kill, and copies that picture until the pause ends. Only a change of the [locked target](input.md#aim-aimjs)
  in the pause has it drawn anew, so that its ring comes and goes at once. Messages, keys,
  the aim, the reticle and the overlays go on, and the next frame shows the newest state. A kill
  during a hit-pause does not make it longer.

**Reduced motion.** While the system asks for less motion (`prefers-reduced-motion`, read by
`isReducedMotion()`), a kill causes neither a shake nor a hit-pause. The particles
stay.

## Effects of a guard ([DefenceEffects.js](../../../frontend/public/DefenceEffects.js))

An `actor_defended` event shows how a [guard](../backend/defence.md#the-guard) met a blow
(`GameStateManager.handleActorDefended()`), by its `how`. An unknown one shows and plays nothing.

- **`block`** throws sparks from the guard, to where whoever holds it looks, as the screen shows that direction.
- **`break`** throws twice as many in light red, over twice as wide an angle.
- **`parry`** throws pale blue ones, and a ring flashes around the hero and grows for `PARRY_FLASH_TIME_SEC` (0.35 s).

## Explosions ([ExplosionEffects.js](../../../frontend/public/ExplosionEffects.js))

An `exploded` event of [Fireball](../backend/spells.md#spells) shows fire on the ground around its `x` and `y`, which grows as far as its `radius` within
`EXPLOSION_GROW_SEC`, and sparks that rise, and all of it fades by `EXPLOSION_TIME_SEC` (`GameStateManager.handleExploded()`).

## Ice and lightning ([NovaEffects.js](../../../frontend/public/NovaEffects.js), [ChainEffects.js](../../../frontend/public/ChainEffects.js))

- **The ring of Frost Nova** lies on the ground around a hero whose `atk` is `nova` (`HeroGameObject.renderGround()`, `drawNova()`), as far as the spell reaches
  (`novaReachOf()` in Progression.js, from the edge of the hero): faint in the wind-up. Then it grows from the hero to there in the first `NOVA_GROW_SHARE` of the
  [recovery](objects.md#clips-animationjs), with frost inside and shards of ice on it, and fades by its end.
- **The path of Chain Lightning**: a `chained` event of the [chain](../backend/spells.md#the-chain) shows jagged lightning along its `points`, from body to body, with sparks
  around each enemy that it struck (`GameStateManager.handleChained()`, `createChainAnimation()`). With nobody struck the sparks are around the hero. It changes its shape every
  `CHAIN_FRAME_MS` and fades by `CHAIN_TIME_SEC`.

## Kill feed ([KillFeed.js](../../../frontend/public/KillFeed.js))

The last kills, at the top right, below the training box if there is one, both at the [overlay
scale](engine.md#camera-camerajs). A line shows the killer's
name, the sign → and the victim's name, each in the player's colour and cut to `OVERLAY_NAME_LENGTH`
(16) characters. It stays for `KILL_FEED_TIME_MS` (4 s), the newest is first, and there are at most
`KILL_FEED_MAX_LINES` (4).

`add()` stores the names and colours when the event arrives, so a player who leaves later stays
named. The line names all who harmed the dead one, joined by " + ", of
those this client holds. An actor the client does not hold at that time, such as a killer who has left, is shown as
"?".

## The main quest ([Story.js](../../../frontend/public/Story.js))

What the page shows of the [main quest](../backend/main-quest.md), at the overlay scale and broken into lines that fit:

- **The goal** of the own hero (`goal` in its state), at the bottom left. The HUD and the health of a boss are above it (`renderGoal()` returns where
  they end). Without a goal, as in a training room, they are at the edge.
- **A new goal** also shows as "New goal: ..." in the upper middle for `NEW_GOAL_TIME_MS` (3 s). The first goal after the page opened the game does not. It waits until the last
  words of a boss are over.
- **The last words** of a boss, from `actor_spoke`, in the lower middle, where its health was, for `LAST_WORDS_TIME_MS` (6 s).

Into another zone the goal goes along, and the words do not (`leaveZone()`).

## Sounds ([Sounds.js](../../../frontend/public/Sounds.js))

The sounds come from the change between an object's old and new server state, like a blow that falls, or from
an event, like a hit. `SOUNDS` describes each as layers of tones and filtered noise, which `SoundPlayer`
makes with the Web Audio API. There are no sound files.

| Sound | When | Found by |
|-------|------|----------|
| `kill` | `actor_died` | `GameStateManager.handleActorDied()` |
| `hit` | `actor_hit` | `GameStateManager.handleActorHit()` |
| `block`, `parry`, `break` | `actor_defended`, by its `how` | `GameStateManager.handleActorDefended()` |
| `stagger` | An actor begins to stagger (`act` becomes `stagger`) | `changeSounds()` in ActorGameObject.js |
| `swing`, `shot` | An actor's blow falls (`sw` goes from `windup` to `recovery` or `strike`): `shot` for an archer, a hunter or a hero with a bow, `swing` for the others, but in an active skill (`atk`) that of the skill | `changeSounds()` in ActorGameObject.js |
| `bash`, `whirl`, `heavy`, `volley`, `challenge`, `firebolt`, `fireball`, `icebolt`, `nova`, `lightning`, `chain` | The blow of a hero's [active skill](../backend/progression.md#active-skills) falls, or its taunt begins | `SKILL_LOOKS` in Weapons.js, by `attackSound` in ActorGameObject.js |
| `explosion` | `exploded` | `GameStateManager.handleExploded()` |
| `roll` | A hero begins to roll (`act` becomes `roll`) | `changeSounds()` of `HeroGameObject` |
| `checkpoint` | A hero touches another checkpoint, or travels to one in its zone (`cp` changes) | `changeSounds()` of `HeroGameObject` |
| `level` | A hero gets a new level (`lvl` grows) | `changeSounds()` of `HeroGameObject` |

- Every player's sounds play, except those in `OWN_ONLY_SOUNDS` (Sounds.js), for now `checkpoint` and `level`:
  `GameStateManager.playSound()` drops them when another player causes them. Those that another player or an
  enemy causes are quieter (`SOUND_OTHERS_VOLUME_RATIO`), but a hit, a kill and a met blow are loud
  also for the one who is hit or killed, or whose guard it was.
- The first state seen of an object makes no sound, so joining a game is silent. A level that a hero got while the page had no connection
  is silent too: `level` does not play before the first full update after a rejoin (`awaitsFullUpdate`).
- The same sound does not start twice within `SOUND_REPEAT_MS` (50 ms).
- Browsers allow sound only after a click or a key, so `unlock()` runs on each one on the page, the
  lobby included, and on each button press of a controller that is read. A browser may still refuse
  a controller's. Until then, and in a browser without Web Audio, `play()` does nothing.

**Mute.** The switch "Sound" in the [settings](react-app.md#gamepage-pagesgamepagejs), which the
[menu](react-app.md#overlay-and-menu) opens, calls `Game.setMuted()`
(GameModule.js), which counts at once. No key does. The choice is kept in `localStorage` under
`adventure-quest.muted`. If it cannot be stored, it holds until the page closes.
