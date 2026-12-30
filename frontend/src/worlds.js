import { useSyncExternalStore } from 'react';

// The worlds that this browser has played, for the lobby. The server keeps no list of anybody's worlds. An
// entry is { code, name, mapType, password, playerName, players, playedAt }, with the time in ms, and there is
// one for each code. players are the newest that the server gave this browser there, as { id, name }, the last one
// first
const STORAGE_KEY = 'adventure-quest.worlds';
const MAX_WORLDS = 20;
// For several tabs, each of which may come back a few times
const MAX_PLAYERS = 10;

const isWorld = (entry) => Boolean(entry) && Number.isFinite(entry.playedAt)
  && [entry.code, entry.name, entry.mapType, entry.password, entry.playerName].every(value => typeof value === 'string')
  && Array.isArray(entry.players) && entry.players.every(player => typeof player?.id === 'string' && typeof player.name === 'string');

// What the storage holds, or null if it is empty or the browser has blocked it
const readText = () => {
  try {
    return window.localStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
};

// The entries that make the list, last played first, with one for each code
const tidy = (entries) => {
  const worlds = entries.filter(isWorld).sort((a, b) => b.playedAt - a.playedAt);
  return worlds.filter(({ code }, i) => worlds.findIndex(world => world.code === code) === i).slice(0, MAX_WORLDS);
};

// The list in a text from the storage. Whatever is no entry is left out
const parseWorlds = (text) => {
  try {
    const entries = JSON.parse(text);
    return Array.isArray(entries) ? tidy(entries) : [];
  } catch {
    return [];
  }
};

// The components that show the list
const listeners = new Set();

// Reads the list again before each change, as another tab may have changed it
const changeWorlds = (change) => {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(tidy(change(parseWorlds(readText())))));
  } catch {
    // Blocked or full: the game works without the list
    return;
  }
  listeners.forEach(listener => listener());
};

export const findWorld = (code) => parseWorlds(readText()).find(world => world.code === code);

// Notes that a world is played now with the player of that ID, in place of its entry before
export const rememberWorld = ({ playerId, ...world }) => changeWorlds(worlds => {
  const before = worlds.find(({ code }) => code === world.code)?.players ?? [];
  const players = [{ id: playerId, name: world.playerName }, ...before].slice(0, MAX_PLAYERS);
  return [...worlds.filter(({ code }) => code !== world.code), { ...world, players, playedAt: Date.now() }];
});

// Changes the name of a world that is in the list
export const renameWorld = (code, name) => {
  const world = findWorld(code);
  if (!world || world.name === name) return;
  changeWorlds(worlds => worlds.map(world => (world.code === code ? { ...world, name } : world)));
};

export const forgetWorld = (code) => changeWorlds(worlds => worlds.filter(world => world.code !== code));

const subscribe = (listener) => {
  listeners.add(listener);
  // Comes when another tab changes the list
  window.addEventListener('storage', listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', listener);
  };
};

// The list of worlds, last played first, which follows its changes
export const useWorlds = () => parseWorlds(useSyncExternalStore(subscribe, readText));
