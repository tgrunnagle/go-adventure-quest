# Travel window

> **Covers**: The prompt at a fire, how the page knows to which fires its hero can travel, the window with them, and where their names come from.
>
> **Code**: [`frontend/public/Travel.js`](../../../frontend/public/Travel.js),
> [`frontend/public/GameModule.js`](../../../frontend/public/GameModule.js),
> [`frontend/src/components/TravelWindow.js`](../../../frontend/src/components/TravelWindow.js),
> [`frontend/src/useMaps.js`](../../../frontend/src/useMaps.js)
>
> **Related**: [Travel](../backend/zones.md#travel), [Names of fires](../backend/maps.md#fires), [Input and aim](input.md),
> [React application](react-app.md), [Game objects](objects.md)

The server decides whether a hero [travels](../backend/zones.md#travel). The page shows the state keys `fires` and `hunted` of its own hero, and sends
which fire the player picks.

## The prompt

`fireToTravelFrom()` gives the nearest fire within `TRAVEL_PX` (36) of the player's living hero, once the hero has touched another one too.
`GameStateManager` calls its `drawPrompt()`, which writes "T to travel" below it. A controller has no button for that, so the text is the same with one.

## The travels in GameModule

`readTravel()` runs with each update. It gives `game.travel`, null where `fireToTravelFrom()` finds no fire, or:

| Key | Meaning |
|-----|---------|
| `here` | The ID of the fire beside the hero |
| `fires` | The IDs of all that it has touched, in the order in which it did |
| `isHunted` | Whether an enemy is after it, so that it cannot travel |

`setTravel()` tells the page of each change with `onTravelChange`. It closes the window as soon as `here` is another one or there is none: when the hero leaves the fire,
has travelled, in its zone or to another one, or dies.

| Method | By | Does |
|--------|----|------|
| `toggleTravel()` | T, **Close (T)** | Opens the window in place of the one that is open, or closes it. Without `game.travel` it opens nothing. T works under the same conditions as the [keys of items](input.md#input-handling-gamemodulejs) |
| `travelTo(id)` | A click on **Travel** | Sends `{type: "travel", target: id}`. The window stays open until the hero is there, as the server may refuse, for 3 s after the last travel for instance |

## The window

[TravelWindow](../../../frontend/src/components/TravelWindow.js) looks and behaves as the [inventory](react-app.md#inventory-window): at the right, and not modal. It lists
the touched fires only, below the name of their zone, in the order of `GET /api/maps`. The one beside the hero has "You are here" in place of a button.
While `isHunted` all buttons are disabled, and the window says "An enemy is after you".

The names come from `GET /api/maps`. `useMaps()` reads it once for a page, when the hero can travel for the first time, and again every 5 s (`RETRY_MS`)
until that has worked. Until then the window says "Loading the fires…".
