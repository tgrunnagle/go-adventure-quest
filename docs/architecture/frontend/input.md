# Input and aim

> **Covers**: The keyboard, the mouse and the controller, how held keys become those that the server gets, the roll, the
> guard, active skills, items, attributes and skills as inputs, and aiming.
>
> **Code**: [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js),
> [`frontend/public/WalkKeys.js`](../../../frontend/public/WalkKeys.js),
> [`frontend/public/Gamepad.js`](../../../frontend/public/Gamepad.js),
> [`frontend/public/Aim.js`](../../../frontend/public/Aim.js)
>
> **Related**: [Game engine and state](engine.md), [Prediction of the own hero](prediction.md), [API client and WebSocket
> communication](protocol.md), [Talk window](talk-window.md),
> [Travel window](travel-window.md)

## Input handling ([GameModule.js](../../../frontend/public/GameModule.js))

- `handleKeyDown/Up` - W, A, S and D walk (see Walking below), without auto-repeat. Space -> one roll per press (see Roll below). Space neither scrolls the page nor presses a focused
  button. These presses are ignored once the canvas has left the page, and when they go to a text
  field of the page, such as the room's name in the window of settings, where they are typed (a
  space too) and not sent. The keys of items (see Items below) act without a modifier or a repeat, and unless they go to a
  field
- `handleEscape` - Escape ends a [conversation](talk-window.md#the-conversation-in-gamemodule), or without one opens and closes the menu (`toggleMenu()`), also on a page whose game has ended, as in the
  [way back](react-app.md#the-way-back). It leaves the key to the browser
  while a modal window is open, which it closes, and for the list of a select, which gives up the focus
- `changeKeys` - Takes in the keys that one device lets go of and presses at once, and sends what that changes. `keysPressed`
  has the devices that hold each key: it is held until none does
- `handleBlur` - When the window loses focus, releases every key of the keyboard and the guard of the mouse, and loses the pad
  (see Controller below). The key-ups would otherwise be lost, and the server steers by the keys it
  believes are held
- `resendMoveKeys` - After each rejoin, and in each new zone, sends a key-down for each of the `walkKeys`. `SPACE` of a controller is not sent again, since it acts when it is pressed, not
  while it is held
- The mouse handlers listen on the whole `document`, not only the canvas, and unlike the key
  handlers do not check that the canvas is on the page.
- `handleCanvasMouseMove` - Stores the mouse position in the window (`mousePosition`) and makes the
  mouse the aim device (`aimWithMouse()`)
- `handleCanvasMouseDown` - A left press sends a `Click` WebSocket message with the place that the mouse aims at (see Aim below), through
  `attack()`, which the pad calls too. A right press raises the guard (see Guard below). Both only on the canvas
  itself, so a click on a button or in a window of the overlay attacks nobody. The texts of the overlay let the mouse through
  to the canvas. The other buttons do nothing, and the release of the left one sends nothing
- `updatePad`, `sendPadChanges`, `losePad` - Controller input (see Controller below)
- `sendDirection` - Current player's aim -> `ClientState` WebSocket message, called each frame and
  before each attack with X and each active skill (see Aim below)

**Walking.** W, A, S and D, the left stick and the D-pad mean ways on the screen, and the server knows ways on the map, which the
[projection](engine.md#camera-camerajs) turns. `turnWalkKeys()` ([WalkKeys.js](../../../frontend/public/WalkKeys.js)) gives
the keys for the server, `walkKeys`, for the held ones, `keysPressed`. Of two opposite held keys the last pressed counts.

| Held | W | W+D | D | S+D | S | S+A | A | W+A |
|---|---|---|---|---|---|---|---|---|
| Sent | W, A | W | W, D | D | S, D | S | S, A | A |

`sendWalkKeys()` sends what a change of the held keys changes in the sent ones as `Key` messages, all in one frame: first the releases, then
the presses, so the server never holds two opposite keys. The [prediction](prediction.md) takes in the sent ones.

**Roll.** Space, or B of a controller, calls `dodge()`, which sends the message `Action` with
`{type: "dodge", direction}` for a living hero. `walkDirection()` gives the direction on the ground of the `walkKeys`, so
the hero rolls where it walks. Without any the hero rolls backwards, away
from the newest aim. The server rolls in the direction from the press, also if the roll has to wait
([the roll](../backend/defence.md#the-roll)). As every input it carries its [seen time](protocol.md#message-types).

**Guard.** The right mouse button and LT hold the [guard](../backend/defence.md#the-guard), while either is held
(`pressGuard()`, `releaseGuard()`).

- **Raising.** Only a press on the canvas does it, for a living hero. The newest aim goes out right before the
  message `Action` with `{type: "guard", isDown: true}`. Each press is sent, also while the other device holds the
  guard: after a guard break the server waits for a new one, and else ignores it.
- **Lowering.** The release of the last device sends `isDown: false`, wherever it happens, also over a window
  (`handleMouseUp()`), as do a loss of focus and of the controller.
- **The browser's menu** stays closed on the canvas, and after a press that began there also elsewhere
  (`handleContextMenu()`).
- **After a rejoin** `resendGuard()` sends the press with `isRepeat: true` if it is still held, unless a blow has
  broken the guard since. The server ignores it too after a break of which the page has not heard. A press
  that found no connection goes out as a release and that press, since the server does not know of it.

**Active skills.** Outside of a [conversation](talk-window.md), in which the keys 1 to 4 and A pick a choice, the keys 1 to 4, and A, LB and a press of the left or the right stick of a controller, call `useSlot(slot)` for the
skill in one of the hero's [slots](../backend/progression.md#slots), 1 to 4 (`slotsOf()` in [Progression.js](../../../frontend/public/Progression.js), from `bar`). It sends the newest aim, and right after
it the message `Action` with `{type: "skill", target}`, and `height` if the mouse is on an enemy (see Aim below). It sends nothing for a dead hero, an empty slot,
or a [skill](../backend/progression.md#active-skills) that does not work (`worksWith()`) with the weapon that the player asked for in the last second, or without such a request with the weapon in hand (`currentWeapon()`). In a cooldown it does send, as the press can wait for the end. The keys act once
while they are held, and under the same conditions as those of items.

**Without stamina.** After each press of an attack, a skill, a roll or the guard, `warnWithoutStamina()` lets the
[stamina bar](objects.md#individual-game-objects) flash if the living hero has none. A spell lets the mana bar flash if there is too little for it (`warnWithoutCost()`).

**Zone map.** `toggleZoneMap()`, on M under the same conditions as the keys of items, opens and closes the
[zone map](react-app.md#zone-map), also for a spectator and a dead hero. `animate()` draws it with `drawZoneMap()`.

**Travel.** T, under the same conditions as the keys of items, calls `toggleTravel()`, which opens and closes the [window with the fires](travel-window.md) while the hero is beside one. No control of a controller does it.

**Lock.** Z, under the same conditions as the keys of items, calls `switchLock()`, which locks the aim on an enemy, changes to another
one or ends the lock (see The lock below). It sends nothing. A dead hero and a spectator lock nobody. No control of a controller does it.

**Items.** A living hero acts with its items through these, which send the message [`Action`](../backend/items.md#actions):

| Method | By | Sends |
|---|---|---|
| `interact()`, `pickUp()` | E, Y of the controller | `{type: "pickup"}`. With an NPC and no item in reach it [talks](talk-window.md#the-conversation-in-gamemodule) instead |
| `nextWeapon()` | Q, RB | `{type: "equip", target}` for the weapon after the current one |
| `equip(id)`, `dropItem(id)` | The buttons of the window | `{type: "equip"/"drop", target: id}` |

`toggleInventory()`, on I, and `toggleHero()`, on K, open and close their window, in place of the one that is open, and send nothing. The keys do nothing for a
spectator, in a text field, or with a modifier. `weaponsOf()` in
[Inventory.js](../../../frontend/public/Inventory.js) has the order of the weapons: the sword, then the held
items by their weapon and their ID, and after the last one the sword again. The server equips only after an
attack, a roll or a stagger, so `nextWeapon()` goes on from the weapon asked for last (`wantedWeapon`, `currentWeapon()`) for `WEAPON_WANTED_MS`
(1.2 s) after that: two presses in an attack go two further. Any other action with items ends that.

**Attributes and skills.** The buttons of the [hero window](react-app.md#hero-window) send the
[actions with attributes](../backend/progression.md#actions-with-attributes), also for a dead hero: `raiseAttribute(id, points)` one `raise` for each point,
no more than are free, `lowerAttribute(id)` and `resetAttributes()`. `learnSkill(id)`, `unlearnSkill(id)` and `resetSkills()` do so for skills. `assignSlot(id, slot)`
sends an [`assign`](../backend/progression.md#slots), with an empty target for no ID. `heroSheet()` in
[Progression.js](../../../frontend/public/Progression.js) reads what the window shows from `lvl`, `attrs`, `skills`, `bar` and `wpn` of the hero.

**Controller** ([Gamepad.js](../../../frontend/public/Gamepad.js)). The client sends the same
messages for a controller as for the keyboard and the mouse, so the server does not know of it.
`animate()` runs these each frame:

1. `updatePad()` takes the first connected controller with the standard mapping (`findPad()`), and
   only while the canvas is on the page, the client has a current player and the window has focus.
   `readPad()` (Gamepad.js) compares it with the last frame. The left stick and the triggers are
   pressed at one level and released below a lower one (the `PAD_*` constants), so one that wavers
   sends nothing more. The right stick has a single threshold, `PAD_AIM_PRESS`. The `CONTROLS` table
   in Gamepad.js says what each control does, and that the D-pad and A are for the choices in a [conversation](talk-window.md).
2. The aim is updated and sent, at once if the frame presses an attack (see Aim below).
3. `sendPadChanges()` sends the rest of what changed: the walk keys and then `SPACE` (`changeKeys()`),
   the guard of LT, the items, the roll of B, the active skills, and the click of RT last. An attack therefore follows the direction aimed in the same frame.

A control that is held when the reading starts counts only after it has been released. That covers
the window getting focus back, a reload, and the press that first makes the browser report the
controller.

When the controller disconnects, or the window loses focus, or the canvas leaves the page,
`losePad()` releases the keys and the guard that it holds.

Browsers report a controller only after a button on it has been pressed, and some only on HTTPS and
`localhost`. Without one, or where reading it throws, the keyboard and the mouse work alone.

## Aim ([Aim.js](../../../frontend/public/Aim.js))

The current player's aim is an angle on the ground in radians, 0 to the east (+x) and positive to the south, as the server has it.
With the mouse it is the angle from the player's place to the one that the mouse aims at (see The place that the mouse aims at below). With a controller, whose right stick points
somewhere on the screen, `updatePad()` turns that into an angle on the ground with `unprojectAngle()` (see Aim device below). `animate()` runs these in order each frame:

1. `updateCanvasScale()` fits the view to the canvas. `updateAim()` (GameModule.js) then stores the pointer, converted from the last mouse position in the
   window to a place on the ground (`toGameCoordinates()`), so a resized or moved canvas does not leave
   it off the cursor. While the controller aims it leaves the mouse out.
2. `GameStateManager.updateAim()`, which it then calls, computes the aim from the stored pointer and the enemies, so
   it stays right while the player or an enemy walks under a still mouse. While the controller
   aims, it takes that angle and places the pointer `PAD_RETICLE_DISTANCE_PX` (120) from the
   player along it, on the ground: on the screen that is nearer up and down than to the sides. Under a lock (see The lock below) the
   angle only places the pointer, and the aim goes to the locked target.
3. `sendDirection()` sends it as `ClientState` when `shouldSendAim()` (Aim.js) allows: the pointer
   position is known, the player exists and is alive, the socket is open, the aim differs from the
   server's by more than `AIM_SEND_TOLERANCE_RAD` the short way round, and `AIM_SEND_INTERVAL_MS`
   has passed since the last send.
4. `render()` draws the frame. `drawReticle()` marks the stored pointer, so
   the reticle stays at the mouse, also while the aim is at an enemy under it. While it shows, `updateCursor()` hides the system
   cursor over the canvas. Spectators get no reticle and keep the cursor.

Comparing with the `dir` last received, rather than sending on mouse moves, restores the aim after the
server changed it, as when a hero comes back to life.

**The place that the mouse aims at.** While the mouse is on the figure (`bodyBox()`) of a living enemy (`isAimedAt`), from the head to the feet, that is the place where
the enemy is drawn. Of several the one with the largest `x + y` counts, which is drawn over the others. Anywhere else, also on a hero, a dead
enemy or an item, it is the pointer, so a player can aim ahead of an enemy. `aimedPlace()` in
[GameStateManager.js](../../../frontend/public/GameStateManager.js) returns it, and the look of the hero, clicks, skills, the guard and a
roll without keys use it. On an enemy it also has `height`, how far the mouse is above the feet of that on the screen. Clicks and skills send it, and the server
lets the arrow or the spell [fly that high](../backend/websocket.md#websocket-protocol). Without a lock a controller aims at no enemy, and it never sends a `height`.

**The lock.** Z locks the aim on an enemy, the locked target (`lockedId` and `lockedTarget` in GameStateManager.js). `switchLock()`
there decides by the living enemy in the view whose figure is nearest to the reticle (`nearestEnemy()`): from the reticle to the middle of its
`bodyBox()`, on the screen in game pixels. An enemy is in the view if a part of its figure is.

| Z is pressed | Then |
|---|---|
| Without a lock | That enemy is the locked target, however far away. Without one, or before the player has aimed, nothing happens |
| With a lock, and that enemy is another one, at most `LOCK_CHANGE_DISTANCE_PX` (48) away | That one is the locked target |
| With a lock, in every other case | The lock ends |

- **What it does.** `aimedPlace()` is the place where the target is drawn, wherever the mouse is, and has no `height`, so that arrows fly at
  the middle of the body. All that uses the aim follows it, RT of a controller too. The reticle stays at the mouse, since it says whom the next Z
  means. A [ring](objects.md#individual-game-objects) marks the target.
- **When it ends by itself.** When the target dies or the page does not hold it any more, or the hero dies (`checkLock()`, after each update), when
  the hero goes to another zone or the page joins again (`handleRejoinGameResponse()`), and when the right stick of a controller aims
  (`handlePadAim()`). No other enemy is locked then. A wall in between and leaving the view do not end it.
- **The server** does not know of it: it gets the same angle and the same place of a click as without a lock.

**The height of the pointer.** The mouse and the reticle are at the height of the middle of a body, `BODY_HEIGHT_PX` (18) over the ground, as
weapons are. So `toGameCoordinates()` takes the place on the ground that far below the mouse, and `drawReticle()` draws the
reticle that far above it.

**Aim device.** The device used last aims. Moving the mouse or pressing one of its buttons makes it
the mouse. Pressing any button or trigger of the controller, or holding its right stick past the
threshold, makes it the controller. `aimAngle` then keeps the last angle when the stick is let go,
also while the player moves. A change to the controller by a button starts at the angle the player
has, or before any aim the one the server has, so the aim does not jump. Under a lock a button does not change the device, so the
reticle stays where it is.

**Attacking with a controller.** RT attacks towards a point `PAD_RETICLE_DISTANCE_PX` from the player along
its aim, where the reticle is, or under a lock towards the target (`aimedPlace()`).

**Aim before an attack, a skill or a guard.** X of a controller attacks, and a skill goes, where the server has the hero looking, which
can be 50 ms old, and a guard covers what is there. So just before their key-down `animate()`, and just before a
guard `pressGuard()` and before a skill `useSlot()`, sends the newest aim without waiting for the interval. It
skips the send only when the aim
matches both the server's last state and the last aim sent, since that state can be older than the send.
