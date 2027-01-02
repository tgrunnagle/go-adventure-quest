# Talk window

> **Covers**: The prompt at an NPC, how the page follows a conversation, the window with the line and the choices, and its keys.
>
> **Code**: [`frontend/public/Talk.js`](../../../frontend/public/Talk.js),
> [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js),
> [`frontend/public/game_objects/NpcGameObject.js`](../../../frontend/public/game_objects/NpcGameObject.js),
> [`frontend/src/components/TalkWindow.js`](../../../frontend/src/components/TalkWindow.js)
>
> **Related**: [NPCs and conversations](../backend/npcs.md), [Input and aim](input.md), [React application](react-app.md),
> [Game objects](objects.md)

The server decides where a [conversation](../backend/npcs.md#the-actions) is. The page shows the state key `talk` of its own hero
and sends what the player does. It never shows the conversation of another hero.

## The prompt

`npcInReach()` gives the nearest NPC within `TALK_PX` (60) of the player's living hero. `GameStateManager` calls its `drawPrompt()`, which
writes its name over it and "E to talk" below it, or "Y to talk" while the player aims with a controller. Only the name is there
while that key does something else: with an item in reach it picks up, and in a conversation (`isTalking`) it begins no other. The page does
not know whether a wall is between the two; then the server ignores the action.

## The conversation in GameModule

`updateTalk()` runs with each update. It reads `talk` with `readTalk()` and sets `game.talk`, null or:

| Key | Meaning |
|-----|---------|
| `name` | The name of the NPC |
| `text` | The line |
| `choices` | `{id, text}` of each choice, in order |
| `got` | What the choice before gave the hero, as `{xp, weapon}` with the name of the weapon, or null. 0 and null for what it did not give |
| `selected` | The place of the choice that the controller is at, or null. A line that comes while the player aims with the mouse has none until the D-pad is pressed up or down, or A. A selection that is there stays when the player goes on to the mouse |

`setTalk()` tells the page of each change with `onTalkChange`. Each line starts with `selected` at its first choice if the
player aims with the controller then.

| Method | By | Does |
|--------|----|------|
| `interact()` | E, Y | Picks up the item in reach, or without one sends `talk` to the NPC in reach |
| `choose(index)` | 1 to 4, a click on a choice | Sends `choose`. In a conversation these keys never use the hotbar, also without a choice for them |
| `leaveTalk()` | Escape, **Leave (Esc)** | Ends the conversation |
| `selectChoice(step)` | The D-pad, up and down | Moves `selected`, from the last choice on to the first |
| `pickChoice()` | A | Sends `choose` for the selected one. With none selected it goes to the first, and on a line without choices it ends the conversation |

**Escape** ends the conversation, and only the next press opens the menu. With the menu open it closes that first. `leaveTalk()` closes the window at once.
Until the server has no conversation any more, or the player begins a new one or rejoins, `isTalkLeft` keeps updates from
before that from opening it again.

**The controller.** `readPad()` is told whether there is a conversation. Then the D-pad gives `choiceStep` and no walk keys, and A
`isChoicePicked` and no slot. As a conversation begins or ends, a held D-pad counts again only after it was let go, so that it
neither walks off nor moves the choice by itself. The left stick walks as always. So do all other keys and buttons work on: the game does not stop for
a conversation.

## The window

[TalkWindow](../../../frontend/src/components/TalkWindow.js) is at the bottom right of the overlay, beside the two who talk, who are in the
middle. It can be open beside the menu or a window of the hero. It has the name, the line, what the hero got ("You got: 150 experience, Longsword"), a button for each choice with its key, and **Leave (Esc)**. The button of the
selected choice has a frame and `aria-current`. As the [other windows](react-app.md#overlay-and-menu), it is not modal, and a click in it is no attack.

`TalkWindow` is rendered without a conversation too: then it has only an empty region with `aria-live="polite"`, which cannot be
seen. Each new line goes into it, with the name and what the hero got, so a screen reader reads it out.
