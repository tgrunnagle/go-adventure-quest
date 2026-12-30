import { useSyncExternalStore } from 'react';
import { currentAccount, useLogin } from './login';

// The worlds that this browser has played, for the lobby. The server keeps no list of anybody's worlds. An
// entry is { code, name, mapType, password, playerName, players, playedAt }, with the time in ms, and there is
// one for each code. With login it also has account, the ID of the account that played it: only that one sees it, and
// has it apart from the entries of others for the same code. Everybody sees an entry without one, and who plays it
// takes it over. players are the newest that the server gave this browser there, as { id, name }, the last one
// first
const STORAGE_KEY = 'adventure-quest.worlds';
const MAX_WORLDS = 20;
// For several tabs, each of which may come back a few times
const MAX_PLAYERS = 10;

const isWorld = (entry) => Boolean(entry) && Number.isFinite(entry.playedAt)
  && ['undefined', 'string'].includes(typeof entry.account)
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

// The entries that make the lists of all accounts, last played first, with one for each code of an account
const tidy = (entries) => {
  const worlds = entries.filter(isWorld).sort((a, b) => b.playedAt - a.playedAt);
  const unique = worlds.filter(({ code, account }, i) => worlds.findIndex(world => world.code === code && world.account === account) === i);
  return unique.filter((world, i) => unique.slice(0, i).filter(({ account }) => account === world.account).length < MAX_WORLDS);
};

// Whether an account, or nobody with undefined, sees an entry
const isSeenBy = (accountId) => ({ account }) => account === undefined || account === accountId;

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

// Whether an entry is the one that the current account sees for a code
const isOwn = (code) => {
  const isSeen = isSeenBy(currentAccount()?.id);
  return (world) => world.code === code && isSeen(world);
};

export const findWorld = (code) => parseWorlds(readText()).find(isOwn(code));

// Notes that a world is played now with the player of that ID, in place of its entry before
export const rememberWorld = ({ playerId, ...world }) => changeWorlds(worlds => {
  const isBefore = isOwn(world.code);
  const before = worlds.find(isBefore)?.players ?? [];
  const players = [{ id: playerId, name: world.playerName }, ...before].slice(0, MAX_PLAYERS);
  return [...worlds.filter(other => !isBefore(other)), { ...world, account: currentAccount()?.id, players, playedAt: Date.now() }];
});

// Changes the name of a world that is in the list
export const renameWorld = (code, name) => {
  const world = findWorld(code);
  if (!world || world.name === name) return;
  changeWorlds(worlds => worlds.map(world => (isOwn(code)(world) ? { ...world, name } : world)));
};

export const forgetWorld = (code) => changeWorlds(worlds => worlds.filter(world => !isOwn(code)(world)));

const subscribe = (listener) => {
  listeners.add(listener);
  // Comes when another tab changes the list
  window.addEventListener('storage', listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', listener);
  };
};

// The list of worlds of the current account, last played first, which follows its changes
export const useWorlds = () => {
  const { account } = useLogin();
  return parseWorlds(useSyncExternalStore(subscribe, readText)).filter(isSeenBy(account?.id));
};
