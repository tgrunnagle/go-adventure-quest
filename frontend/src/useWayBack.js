import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LoginError } from './login';
import { failureText, joinWorld } from './play';
import { findWorld } from './worlds';

// The waits before each further try while the world cannot be opened yet
const RETRY_DELAYS_MS = [2000, 4000, 8000, 16000, 30000];

// A page goes back at most this often within the time. Two tabs with one address could otherwise throw each other
// out for ever
const MAX_WAYS_BACK = 2;
const WAYS_BACK_WITHIN_MS = 5 * 60 * 1000;

// Failures that may not recur on a later try, as while the server starts: no answer, 429, 502, 503 and 504, and
// a login that cannot be renewed yet
const isTemporary = (error) => (error instanceof LoginError ? error.isTemporary : !error.response) || [429, 502, 503, 504].includes(error.response?.status);

// How long the server asks to wait, or 0
const retryAfterMs = (error) => 1000 * (Number(error.response?.headers?.['retry-after']) || 0);

// Brings the page back into its world when the server does not know its room or its player any more, by a join with
// the password that the list of worlds keeps. Returns
// - goBack(reason, player), which starts that, with the server's reason and the player as { code, playerId,
//   isSpectator }. The page has these from its address, which anybody can write. So the player must be one that
//   this browser was given, and its name comes from the list
// - endLogin(reason), for a game that needs a new sign-in to go on
// - wayBack, where it stands: null, or { isOver, needsLogin, text } with what the page shows. It is over once the page
//   has given up. If it needs a login, a sign-in leads back into the world
export const useWayBack = () => {
  const navigate = useNavigate();
  const [wayBack, setWayBack] = useState(null);
  // The way back that is under way, as { isGivenUp, timer, hasLostAnswer }, and when the ways back of this page began
  const current = useRef(null);
  const begunAt = useRef([]);
  // The browser's Back button leaves the game open, and it may lose its player while the page is gone
  const isShown = useRef(false);

  const giveUp = useCallback(() => {
    if (!current.current) return;
    current.current.isGivenUp = true;
    clearTimeout(current.current.timer);
    current.current = null;
  }, []);

  useEffect(() => {
    isShown.current = true;
    return () => {
      isShown.current = false;
      giveUp();
    };
  }, [giveUp]);

  const goBack = useCallback((reason, { code, playerId, isSpectator }) => {
    if (!isShown.current) return;
    giveUp();
    const end = (text) => setWayBack({ isOver: true, text });

    const world = findWorld(code);
    const player = world?.players.find(({ id }) => id === playerId);
    if (!player) {
      end(reason);
      return;
    }
    const now = Date.now();
    begunAt.current = begunAt.current.filter(at => now - at < WAYS_BACK_WITHIN_MS);
    if (begunAt.current.length >= MAX_WAYS_BACK) {
      end(`${reason}. This page has come back too often in a short time, and does not try again`);
      return;
    }
    begunAt.current.push(now);

    // hasLostAnswer: a try got no answer, but may have reached the server. Its player then holds the name for 10 s
    // (NAME_CONNECT_TIMEOUT in backend/pkg/engine/server/game_room.go), and the next try can meet it
    const run = { isGivenUp: false, timer: null, hasLostAnswer: false };
    current.current = run;
    // The address changes at once when the player leaves the page, a moment before the page is gone
    const path = window.location.pathname;
    const isGivenUp = () => run.isGivenUp || window.location.pathname !== path;
    const join = async (tries) => {
      setWayBack({ isOver: false, text: 'Going back into the world...' });
      try {
        const url = await joinWorld({ playerName: player.name, code, password: world.password, isSpectator },
          isGivenUp);
        if (isGivenUp()) return;
        current.current = null;
        setWayBack(null);
        // In place of the old address, so that the Back button leads to the lobby
        navigate(url, { replace: true });
      } catch (error) {
        if (isGivenUp()) return;
        if (!error.response && !(error instanceof LoginError)) run.hasLostAnswer = true;
        const isOwnName = run.hasLostAnswer && error.response?.status === 409;
        if (!(isTemporary(error) || isOwnName) || tries >= RETRY_DELAYS_MS.length) {
          current.current = null;
          setWayBack({ isOver: true, needsLogin: error instanceof LoginError && !error.isTemporary, text: failureText(error) });
          return;
        }
        const delayMs = Math.max(RETRY_DELAYS_MS[tries], retryAfterMs(error));
        setWayBack({ isOver: false, text: `${failureText(error)}. Trying again in ${Math.ceil(delayMs / 1000)} s...` });
        run.timer = setTimeout(() => join(tries + 1), delayMs);
      }
    };
    join(0);
  }, [giveUp, navigate]);

  const endLogin = useCallback((reason) => {
    giveUp();
    setWayBack({ isOver: true, needsLogin: true, text: reason });
  }, [giveUp]);

  return { wayBack, goBack, endLogin };
};
