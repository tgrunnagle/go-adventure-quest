// What the client has to know of each game that a server can run, by the name the server gives it.
//   walkKeys: the keys that do something for as long as they are held
//   pressAims: whether a press of the left mouse button acts at its point, rather than its release
//   hasItems: whether players pick up, equip and drop items
const GAMES = {
    archery: { walkKeys: ['A', 'D'], pressAims: false, hasItems: false },
    quest: { walkKeys: ['W', 'A', 'S', 'D'], pressAims: true, hasItems: true },
};

export const rulesOf = (name) => Object.hasOwn(GAMES, name ?? '') ? GAMES[name] : GAMES.archery;
