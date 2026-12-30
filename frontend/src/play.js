import { createGame, joinGame } from './Api';
import { LoginError, currentAccount } from './login';
import { rememberWorld } from './worlds';

// What the page shows when a request fails: the server's reason, if it answered with one, or why there is no login
export const failureText = (error) => {
  if (error instanceof LoginError) return error.message;
  const reason = error.response?.data?.error;
  return reason && typeof reason === 'string' ? reason : 'Failed to connect to server';
};

// The name that a player gets: that of the account, which the server takes too, or else the one it chose
const nameFor = (playerName) => currentAccount()?.name ?? playerName;

// The address of the game page for the answer to a create or a join
export const gameUrl = (response) => {
  const params = new URLSearchParams({
    roomId: response.roomId,
    playerId: response.playerId,
    playerToken: response.playerToken,
    roomCode: response.roomCode,
    isSpectator: Boolean(response.isSpectator),
    canvasSizeX: response.canvasSizeX,
    canvasSizeY: response.canvasSizeY,
  });
  if (response.trainingMode) {
    params.set('trainingMode', true);
    params.set('tickMultiplier', response.tickMultiplier);
    if (response.maxGameDurationSec) params.set('maxGameDurationSec', response.maxGameDurationSec);
    if (response.maxKills) params.set('maxKills', response.maxKills);
  }
  return `/game?${params}`;
};

// Creates a world and puts it in the list of this browser. Returns the address of its game page
export const createWorld = async ({ playerName, roomName, mapType }) => {
  const response = await createGame({ playerName, roomName, mapType });
  const name = nameFor(playerName);
  if (response.saved) {
    rememberWorld({ code: response.roomCode, name: response.roomName, mapType, password: response.roomPassword, playerName: name, playerId: response.playerId });
  }
  return gameUrl(response);
};

// How long a join waits for one before it that its page gave up
const GIVEN_UP_JOIN_TIMEOUT_MS = 2000;

// Settles when the newest join is over, and with it the leave of one that was given up
let lastJoin = Promise.resolve();

// Joins a world, or a training room as a spectator, and puts a world in the list of this browser. Returns the
// address of its game page. The page first leaves the game that it has open, or the server could refuse the
// player for its own name. Once isGivenUp() is true nobody wants the join any more: the player leaves again,
// and there is no address
export const joinWorld = ({ playerName, code, password, isSpectator = false }, isGivenUp = () => false) => {
  const before = lastJoin;
  const join = async () => {
    await Promise.race([before, new Promise(resolve => setTimeout(resolve, GIVEN_UP_JOIN_TIMEOUT_MS))]);
    await window.gameInstance?.exitGame();
    if (isGivenUp()) return null;
    const response = await joinGame({ playerName, roomCode: code, roomPassword: password, isSpectator });
    if (isGivenUp()) {
      await window.gameInstance?.leavePlayer(response);
      return null;
    }
    if (response.saved) {
      rememberWorld({ code: response.roomCode, name: response.roomName, mapType: response.mapType, password, playerName: nameFor(playerName), playerId: response.playerId });
    }
    return gameUrl(response);
  };
  const joining = join();
  lastJoin = joining.catch(() => {});
  return joining;
};
