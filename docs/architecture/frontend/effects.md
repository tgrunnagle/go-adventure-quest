# Effects, kill feed and sounds

> **Covers**: Shot and catch cues, kill effects, the kill feed and sounds.
>
> **Code**: in `frontend/public/`:
> [`PlayerGameObject.js`](../../../frontend/public/game_objects/PlayerGameObject.js),
> [`KillEffects.js`](../../../frontend/public/KillEffects.js),
> [`KillFeed.js`](../../../frontend/public/KillFeed.js),
> [`KillCalls.js`](../../../frontend/public/KillCalls.js),
> [`Sounds.js`](../../../frontend/public/Sounds.js)
>
> **Related**: [Game objects](objects.md), [Rendering: sprites, blocks and render
> order](rendering.md)

## Shot cues ([PlayerGameObject.js](../../../frontend/public/game_objects/PlayerGameObject.js))

Every player, the current one and every other, shows small pixel-art cues at the tip of its bow as
its shot changes: frames of `cues.png` (`SHOT_CUES` in Sprites.js), each shown for `CUE_FRAME_SEC`
(0.08 s), centred `SHOT_CUE_OFFSET_PX` (6 px) past the edge of its body along the snapped aim. The
server is authoritative: it breaks a shot held `ArrowOverchargeBreakSec` past full charge and starts
a shot cooldown (`sht`, `shts` and `shcd` in the player's state; see
[backend/game-objects.md](../backend/game-objects.md#player)). The cues only show it. Only the
player's own cues are heard (see Sounds below).

| When | Cue | Sound |
|------|-----|-------|
| The shot reaches full charge, `SHOT_FULL_CHARGE_SEC` after it started | A gold and white glint, 3 frames | `fullCharge` |
| The last `SHOT_SHAKE_SEC` before the break | No cue: the bow shakes (see [Player sprite](rendering.md#player-sprite-playerposejs)) | None |
| The shot breaks | A red X that bursts into a grey puff with splinters, 3 frames | `break` |
| The shot cooldown ends: `SHOT_COOLDOWN_SEC` (0.5 s) after a release that fires, `SHOT_BREAK_COOLDOWN_SEC` (1 s) after a break | A small pale pip, 2 frames, only while the player has an arrow, since the server ignores a press without one | `ready` |

**Timed from observed transitions.** `shts` and `shcd` are server milliseconds (on the sim clock
each update carries as `simTimeMs`, which the cues do not use), so the client times each cue from
when it sees the transition (`performance.now()`), off by network latency. `setServerState()` hands
each update to `updateShotIndicator()`: `sht` going true starts the charging state, and `sht` going
false starts the broken state when `isShotBreak()` recognises a break (its comment gives the rule,
including the room-reset guard); any other end of the shot removes it. A break, and a release that
fires (`ac` drops), also start `shotCooldown`, whose end shows the pip. A cancel starts none, and a
death or a new charge clears it. A release that fires drops `ac`, so `isShotBreak()` returns false
for it. The `shcd - shts` threshold is a second guard, for an update in which `ac` did not drop (a
release and a pickup together): it holds while `ArrowShotCooldownSec` stays under 0.98 s, since a
release then moves `shcd` to at most 1.82 s plus 0.5 s past `shts`, below a break's 2.8 s. The first
state seen for a player only sets a baseline, so a player seen mid-charge or mid-cooldown shows
nothing until its next transition.

`shotCue()` gives the cue in progress as its frames, its start, its plain colour and what to do once
it is over, and `renderShotCue()` draws the frame that is due each frame, before the name and arrow
count, with `cueFrame()` and `drawCueSprite()`, which the catch cues share. Until the cue sheet
loads, a cue is a square of its plain colour that shrinks with each frame. The cues are not
`AnimationsManager` effects because a break and a cooldown's end have no server event to start one.

## Catch cues and flash ([PlayerGameObject.js](../../../frontend/public/game_objects/PlayerGameObject.js))

A right click while not drawing opens the server's catch window (see
[backend/game-objects.md](../backend/game-objects.md#player), Catching). The client shows what the
state says, `cth` (window open) and `ccd` (cooldown end), with pixel-art corners around the player,
frames of `cues.png` (`CATCH_CUES` in Sprites.js) centred on it, for every viewer. Only the player's
own are heard (see Sounds below).

| When | Cue | Sound |
|------|-----|-------|
| The window opens | Teal corners that close in, 2 frames, the last kept while `cth` is true | `catchOpen` |
| The window closes without a catch | Grey corners that spread out, 2 frames | `catchMiss` |
| The cooldown after the miss ends | Teal dots at the corners, 2 frames | `catchReady` |

- **Timing.** Like the shot cues they are timed from what the client sees, in
  `updateCatchIndicator()`: the miss starts when the window closes, and the cooldown ends
  `CATCH_COOLDOWN_SEC` (0.75 s) after the window opened, so a window that a shot cut short waits
  longer. The press sets `ccd` to the cooldown's end and a catch sets it back to the time of the
  catch, so a window that closes with the `ccd` it opened with was a miss, also with a full quiver.
  A catch, a room reset and a death end the cues. A window already open in the first state seen of a
  player shows nothing. `catchCue()` and `renderCatchCue()` draw them, and `takeCatchSounds()` gives
  their sounds. Until the cue sheet loads, a cue is an outline of the player's circle, grey after a
  miss.
- **Flash.** An `arrow_caught` event draws a ring that grows from the event's position and fades in
  `CATCH_FLASH_TIME_SEC` (0.25 s), `createCatchFlash()` in
  [AnimationsManager.js](../../../frontend/public/AnimationsManager.js). It needs no player, so it
  also shows for one the client does not hold.

A catch that gains an arrow plays the `pickup` sound, like any arrow gained.

## Kill effects ([KillEffects.js](../../../frontend/public/KillEffects.js))

A `player_died` event makes a kill felt, on top of the blink of the body:

- **Particles.** `createBurstAnimation()` throws 12 squares in the victim's colour from the event's
  position. They fall and are gone after `KILL_PARTICLE_TIME_SEC` (0.6 s).
- **Shake.** `Impact.shakeOffset()` moves the world by at most `SHAKE_MAX_PX` (6 px), fading to
  nothing in `SHAKE_TIME_SEC` (0.25 s). Another kill restarts it and does not add to it. Only what
  `drawWorld()` draws moves, the names above the players included. The overlays and the reticle
  stay, and the aim is computed without it. The theme's plain backdrop colour is first filled over
  the whole canvas, so the moved world leaves no earlier frame at the edges.
- **Hit-pause.** A few frames held still at a kill, for `HIT_PAUSE_MS` (60 ms), only if the current
  player is the killer or the victim. `renderWorld()` draws the world once to an offscreen canvas,
  on the first frame after the kill, and copies that picture until the pause ends. Messages, keys,
  the aim, the reticle and the overlays go on, and the next frame shows the newest state. A kill
  during a hit-pause does not make it longer.

**Reduced motion.** While the system asks for less motion (`prefers-reduced-motion`, read by
`isReducedMotion()`), a kill causes neither a shake nor a hit-pause. The particles
stay, and so does the quiver of a landing arrow.

## Kill feed ([KillFeed.js](../../../frontend/public/KillFeed.js))

The last kills, at the top right, below the training box if there is one. A line shows the killer's
name, an arrow and the victim's name, each in the player's colour and cut to `OVERLAY_NAME_LENGTH`
(16) characters. It stays for `KILL_FEED_TIME_MS` (4 s), the newest is first, and there are at most
`KILL_FEED_MAX_LINES` (4).

`add()` stores the names and colours when the event arrives, so a player who leaves later stays
named. The death of an enemy of the quest (`actor_died`) names all who harmed it, joined by " + ", of
those this client holds. A player the client does not hold at that time, such as a killer who has left, is shown as
"?".

**Calls.** A line can end with a call in `KILL_FEED_CALL_COLOR`, a gold. `KillCalls.call()` in
[KillCalls.js](../../../frontend/public/KillCalls.js) works it out from the `player_died` events
this client has seen, so who joined late sees fewer calls, and the server sends nothing for it:

- **Revenge**: a kill of the player who killed the killer last. The line says "Revenge!". A
  revenge settles the score: the same death does not count for a second one, so if B kills A again,
  with no death of B in between, that line says nothing.
- **Double kill**: a kill at most `DOUBLE_KILL_MS` (2 s) after the killer's last kill. The line
  says "Double kill!", also when it is a revenge too, and also for the second of two deaths
  one blast makes. Times are on the server's sim clock, the `simTimeMs` of the message that carries
  the event, so network latency does not count. A third kill as soon after gets the same call: there
  are no calls for three or more.
- A death that gives nobody a kill, such as a suicide, calls out nothing and counts for neither.

`KillCalls.reset()` forgets every kill, when the client joins or rejoins a room and when the game is
left.

## Sounds ([Sounds.js](../../../frontend/public/Sounds.js))

The sounds come from the change between an object's old and new server state, like a shot's break,
or from the times the client keeps of such a change, like a full charge and the end of a cooldown,
so the server sends nothing for them, except for a kill, which has an event. `SOUNDS` describes each
as layers of tones and filtered noise, which `SoundPlayer` makes with the Web Audio API. There are
no sound files.

| Sound | When | Found by |
|-------|------|----------|
| `shot` | `sht` ends and `ac` drops | `PlayerGameObject.changeSounds()` |
| `fullCharge` | A player's shot reaches full charge | `PlayerGameObject.takeFullCharge()`, asked each frame |
| `break` | `sht` ends with a break (`isShotBreak()`) | `PlayerGameObject.changeSounds()` |
| `ready` | The shot cooldown after a release that fires or a break ends, while the player has an arrow | `PlayerGameObject.takeShotReady()`, asked each frame |
| `catchOpen`, `catchMiss`, `catchReady` | A catch window opens, closes without a catch, or the cooldown after the miss ends | `PlayerGameObject.takeCatchSounds()`, asked each frame |
| `dashReady` | The dash cooldown, `DASH_COOLDOWN_SEC` (0.5 s) from a dash (`dsh` true with a new `dcd`), ends, or later once a committed player can move again | `PlayerGameObject.takeDashReady()`, asked each frame |
| `landing` | An arrow's `ag` becomes true | `ArrowGameObject.changeSounds()` |
| `pickup` | `ac` grows on a player that lives and lived before, and `shcd` did not change (a room reset refills the arrows too, but it also moves `shcd`) | `PlayerGameObject.changeSounds()` |
| `kill` | `player_died` or `actor_died` | `GameStateManager.handlePlayerDied()`, `handleActorDied()` |
| `hit` | `actor_hit` | `GameStateManager.handleActorHit()` |
| `swing`, `checkpoint` | An actor's blow falls (`sw` goes from `windup` to `recovery` or `strike`), for an archer, a hunter or a hero with a bow with the sound `shot`; a hero touches another checkpoint (`cp` changes) | `changeSounds()` in ActorGameObject.js |

- Every player's sounds play, except the cues of another player's bow, catch and dash, the sounds in
  `OWN_ONLY_SOUNDS` (Sounds.js): `GameStateManager.playSound()` drops them when another player
  causes them, though every player sees the bow and catch cues. Those that another player causes are
  quieter (`SOUND_OTHERS_VOLUME_RATIO`): an arrow's landing is caused by its owner, and a kill by
  the killer (`GameStateManager.playSoundOf()`).
- The first state seen of an object makes no sound, so joining a game is silent.
- The same sound does not start twice within `SOUND_REPEAT_MS` (50 ms).
- A cue sound the client times itself (`ready`, `dashReady` and the catch's) plays only within
  `CUE_SOUND_LATE_MS` (250 ms) of when it is due (`PlayerGameObject.takeDue()`), so a page that was
  hidden does not play stale ones when it shows again.
- Browsers allow sound only after a click or a key, so `unlock()` runs on each one on the page, the
  lobby included, and on each button press of a controller that is read. A browser may still refuse
  a controller's. Until then, and in a browser without Web Audio, `play()` does nothing.

**Mute.** M and the button below the canvas call `Game.toggleMuted()` (GameModule.js), which tells
React through the `onMutedChange` callback. The choice is kept in `localStorage` under
`adventure-quest.muted`. If it cannot be stored, it holds until the page closes.
