import { act, fireEvent, render, screen } from '@testing-library/react';
import App from './App';
import { joinGame, listBots } from './Api';
import { rememberWorld } from './worlds';

// The way back of a game page into its world, in the whole app: the pages, the list of worlds and joinWorld() are
// the real ones. The server's answers come from a stand-in for Api.js, the game engine from one for
// window.gameInstance, and the time from Jest
jest.mock('./Api', () => ({ joinGame: jest.fn(), listBots: jest.fn() }));

const MINUTE = 60_000;
const GONE = 'Player not found in room';
const UNAVAILABLE = 'This world cannot be opened now, try again later';
const NAME_TAKEN = 'Alice is playing in this game';

// What the server answers to a join
const refusal = (status, error, headers = {}) => () => Promise.reject(Object.assign(new Error(error), { response: { status, headers, data: { error } } }));
const noAnswer = () => Promise.reject(new Error('timeout of 5000ms exceeded'));
const admission = (playerId) => () => Promise.resolve({
  saved: true, roomId: 'room', roomCode: 'CODE', roomName: 'Dusk', playerId, playerToken: `token-${playerId}`, canvasSizeX: 800, canvasSizeY: 800,
});

const addressOf = (playerId) => `/game?roomId=room&playerId=${playerId}&playerToken=token-${playerId}&roomCode=CODE&canvasSizeX=800&canvasSizeY=800`;
const address = () => window.location.pathname + window.location.search;

let answers;
// When each join was sent, in seconds after losePlayer()
let joins;
let lostAt;

// Lets time pass, and whatever waits for it or for an answer go on
const pass = (ms) => act(async () => {
  // The joins go through several promises, some of which set a timer
  for (let i = 0; i < 20; i++) await Promise.resolve();
  jest.advanceTimersByTime(ms);
  for (let i = 0; i < 20; i++) await Promise.resolve();
});

// Opens the game page of the player 'first'
const openGame = async () => {
  render(<App />);
  await pass(0);
};

// The server does not know the page's player any more, as the game engine reports it, and answers the joins after
// that with these
const losePlayer = async (...newAnswers) => {
  answers = newAnswers;
  joins = [];
  lostAt = Date.now();
  const callbacks = window.gameInstance.initGame.mock.calls.at(-1).at(-1);
  await act(async () => callbacks.onGone(GONE));
  await pass(0);
};

const status = () => screen.queryByRole('status');
const lobbyButton = () => screen.queryByRole('button', { name: 'Back to the lobby' });

beforeEach(() => {
  jest.useFakeTimers();
  listBots.mockRejectedValue(Object.assign(new Error(), { response: { status: 409 } }));
  joinGame.mockImplementation(() => {
    joins.push((Date.now() - lostAt) / 1000);
    return answers.shift()();
  });
  window.gameInstance = {
    initGame: jest.fn(), exitGame: jest.fn(() => Promise.resolve()), leavePlayer: jest.fn(() => Promise.resolve()), setOpenWindow: jest.fn(),
  };
  window.localStorage.clear();
  rememberWorld({ code: 'CODE', name: 'Dusk', password: 'PASSWORD', playerName: 'Alice', playerId: 'first' });
  window.history.pushState(null, '', addressOf('first'));
});

afterEach(() => {
  jest.useRealTimers();
  delete window.gameInstance;
});

test('AC2.1: while joins get a 503 the page says so and tries again, and then goes on at the new address', async () => {
  await openGame();
  const entries = window.history.length;
  await losePlayer(refusal(503, UNAVAILABLE), refusal(503, UNAVAILABLE), admission('second'));
  expect(joinGame).toHaveBeenLastCalledWith({ playerName: 'Alice', roomCode: 'CODE', roomPassword: 'PASSWORD' });
  expect(status()).toHaveTextContent(`${UNAVAILABLE}. Trying again in 2 s...`);
  expect(lobbyButton()).toBeNull();

  await pass(2000);
  expect(status()).toHaveTextContent(`${UNAVAILABLE}. Trying again in 4 s...`);
  expect(lobbyButton()).toBeNull();
  expect(address()).toBe(addressOf('first'));

  await pass(4000);
  expect(joins).toEqual([0, 2, 6]);
  expect(status()).toBeNull();
  expect(address()).toBe(addressOf('second'));
  // In place of the old address, so that Back leads to the lobby
  expect(window.history.length).toBe(entries);
});

test('AC2.1: tries again after 2, 4, 8, 16 and 30 s, and gives up after the sixth refusal', async () => {
  await openGame();
  await losePlayer(...Array(7).fill(refusal(503, UNAVAILABLE)));
  for (const seconds of [2, 4, 8, 16, 30]) {
    expect(status()).toHaveTextContent(`${UNAVAILABLE}. Trying again in ${seconds} s...`);
    expect(lobbyButton()).toBeNull();
    const sent = joins.length;
    await pass(seconds * 1000 - 1);
    expect(joins).toHaveLength(sent);
    await pass(1);
    expect(joins).toHaveLength(sent + 1);
  }
  expect(joins).toEqual([0, 2, 6, 14, 30, 60]);
  expect(status()).toHaveTextContent(UNAVAILABLE);
  expect(status()).not.toHaveTextContent('Trying again');
  expect(lobbyButton()).toBeVisible();

  await pass(10 * MINUTE);
  expect(joins).toHaveLength(6);
});

test('AC2.2: after a join without an answer a 409 is tried again, as the lost join may hold the name', async () => {
  await openGame();
  await losePlayer(noAnswer, refusal(409, NAME_TAKEN), refusal(409, NAME_TAKEN), admission('second'));
  expect(status()).toHaveTextContent('Failed to connect to server. Trying again in 2 s...');
  await pass(2000);
  expect(status()).toHaveTextContent(`${NAME_TAKEN}. Trying again in 4 s...`);
  expect(lobbyButton()).toBeNull();
  await pass(4000);
  await pass(8000);
  expect(joins).toEqual([0, 2, 6, 14]);
  expect(status()).toBeNull();
  expect(address()).toBe(addressOf('second'));
});

test.each([
  ['at the first join', [], 0],
  ['after a 503', [refusal(503, UNAVAILABLE)], 2000],
])('AC2.3: a 409 %s ends the way back at once', async (_, before, ms) => {
  await openGame();
  await losePlayer(...before, refusal(409, NAME_TAKEN));
  await pass(ms);
  expect(status()).toHaveTextContent(NAME_TAKEN);
  expect(status()).not.toHaveTextContent('Trying again');
  expect(lobbyButton()).toBeVisible();
  expect(joins).toHaveLength(before.length + 1);

  await pass(5 * MINUTE);
  expect(joins).toHaveLength(before.length + 1);
  expect(status()).toHaveTextContent(NAME_TAKEN);
  expect(address()).toBe(addressOf('first'));
});

test('AC2.3: a page whose name has joined from another tab since tries to join, and ends with the reason', async () => {
  await openGame();
  // The other tab's join has put its player first in the list of this browser
  rememberWorld({ code: 'CODE', name: 'Dusk', password: 'PASSWORD', playerName: 'Alice', playerId: 'other-tab' });
  await losePlayer(refusal(409, NAME_TAKEN));
  expect(joins).toEqual([0]);
  expect(status()).toHaveTextContent(NAME_TAKEN);
  expect(lobbyButton()).toBeVisible();
  await pass(5 * MINUTE);
  expect(joins).toEqual([0]);
});

const TOO_MANY = refusal(429, 'Too many requests, try again later', { 'retry-after': '5' });

test('AC2.4: a 429 that asks for 5 s is tried again after 5 s and not after 2', async () => {
  await openGame();
  await losePlayer(TOO_MANY, admission('second'));
  expect(status()).toHaveTextContent('Too many requests, try again later. Trying again in 5 s...');
  await pass(4999);
  expect(joins).toEqual([0]);
  await pass(1);
  expect(joins).toEqual([0, 5]);
  expect(address()).toBe(addressOf('second'));
});

test('AC2.4: no join follows once the player has left the page meanwhile', async () => {
  await openGame();
  await losePlayer(TOO_MANY, admission('second'));
  await pass(1000);
  // In the menu, which is closed
  fireEvent.click(screen.getByRole('button', { name: 'Exit Game', hidden: true }));
  expect(address()).toBe('/');
  await pass(5 * MINUTE);
  expect(joins).toEqual([0]);
  expect(address()).toBe('/');
});

test('AC2.5: the third way back within 5 minutes ends with the reason and sends no join', async () => {
  await openGame();
  await losePlayer(admission('second'));
  expect(address()).toBe(addressOf('second'));
  await pass(4 * MINUTE);
  await losePlayer(admission('third'));
  expect(address()).toBe(addressOf('third'));
  await pass(MINUTE - 1);

  await losePlayer(admission('fourth'));
  expect(status()).toHaveTextContent(`${GONE}. This page has come back too often in a short time`);
  expect(lobbyButton()).toBeVisible();
  await pass(5 * MINUTE);
  expect(joins).toEqual([]);
  expect(address()).toBe(addressOf('third'));
});

test('AC2.5: a third way back more than 5 minutes after the first is tried', async () => {
  await openGame();
  await losePlayer(admission('second'));
  await pass(4 * MINUTE);
  await losePlayer(admission('third'));
  await pass(MINUTE + 1);

  await losePlayer(admission('fourth'));
  expect(joins).toEqual([0]);
  expect(status()).toBeNull();
  expect(address()).toBe(addressOf('fourth'));
});
