import React, { useCallback, useEffect, useRef, useState } from 'react';
import { addBot, listBots, removeBot } from '@/Api';
import { nextBotName } from '@/botNames';
import { LoginError } from '@/login';

// How often the list is asked for, so that the page shows what others did
const LIST_INTERVAL_MS = 10000;

// How the server answers for the list in a game that has no bot players
const NO_BOT_PLAYERS_STATUS = 409;

// The key of the add request among those that run
const ADD = 'add';

// The difficulties a bot can have, as the server and the page name them
const DIFFICULTIES = [
  { value: 'easy', label: 'Easy' },
  { value: 'medium', label: 'Medium' },
  { value: 'hard', label: 'Hard' },
];

// The error to show for a refused request: the server's own, if it gave one, or why there is no login
const errorOf = (err) => (err instanceof LoginError && err.message) || err.response?.data?.error || 'The request failed';

// The "Bots" section of the game page: the room's bots for everybody in the game, and for the
// game master buttons to add and remove them. It is hidden while the list cannot be had, as
// without the Bot Service, and for others while there is no bot. In a game without bot players it
// stays hidden, and asks no more. onLoginEnded, which must not change, gets the reason once the login has ended.
const BotsPanel = ({ roomId, playerToken, isGameMaster, onLoginEnded }) => {
  // null while the list cannot be had
  const [bots, setBots] = useState(null);
  // False once the server has said that the game has no bot players
  const [hasBotPlayers, setHasBotPlayers] = useState(true);
  // The keys of the requests that run: ADD and the IDs of bots being removed
  const [running, setRunning] = useState(() => new Set());
  const [error, setError] = useState(null);
  // The difficulty of the bot that "Add bot" adds
  const [difficulty, setDifficulty] = useState('medium');

  // Counts the requests for the list, so that only the newest one's answer is shown
  const latestList = useRef(0);

  const refresh = useCallback(async () => {
    const request = ++latestList.current;
    let list = null;
    try {
      list = await listBots(roomId, playerToken);
    } catch (err) {
      // The section hides until the list can be had again
      if (err.response?.status === NO_BOT_PLAYERS_STATUS) setHasBotPlayers(false);
      if (err instanceof LoginError && !err.isTemporary) onLoginEnded(err.message);
    }
    if (request === latestList.current) setBots(list);
  }, [roomId, playerToken, onLoginEnded]);

  useEffect(() => {
    if (!hasBotPlayers) return undefined;
    const lists = latestList;
    refresh();
    const timer = setInterval(refresh, LIST_INTERVAL_MS);
    return () => {
      clearInterval(timer);
      // An answer that comes after this is not shown
      lists.current++;
    };
  }, [refresh, hasBotPlayers]);

  // Runs one request of a button, with its button disabled until the list after it is there, so
  // that the name of the next bot counts the bot just added
  const run = async (key, request) => {
    setRunning(keys => new Set(keys).add(key));
    setError(null);
    try {
      await request();
    } catch (err) {
      setError(errorOf(err));
    }
    await refresh();
    setRunning(keys => {
      const rest = new Set(keys);
      rest.delete(key);
      return rest;
    });
  };

  // A clicked button gives up the focus, so that Space rolls and does not press it again
  const handleAdd = (event) => {
    event.currentTarget.blur();
    const playerName = nextBotName(bots ?? []);
    run(ADD, () => addBot(roomId, playerToken, { difficulty, playerName }));
  };

  const handleRemove = (event, botId) => {
    event.currentTarget.blur();
    run(botId, () => removeBot(roomId, playerToken, botId));
  };

  if (bots === null || (!isGameMaster && bots.length === 0)) {
    return null;
  }

  return (
    <section className="bots-panel" aria-label="Bots">
      <span className="bots-title">Bots:</span>
      {bots.length === 0 && <span>none</span>}
      <ul className="bots-list">
        {bots.map(bot => (
          <li key={bot.botId}>
            <strong>{bot.playerName}</strong>
            {isGameMaster && (
              <button
                type="button"
                className="btn bots-button"
                aria-label={`Remove ${bot.playerName}`}
                disabled={running.has(bot.botId)}
                onClick={(event) => handleRemove(event, bot.botId)}
              >
                Remove
              </button>
            )}
          </li>
        ))}
      </ul>
      {isGameMaster && (
        <select
          className="bots-choice"
          aria-label="Difficulty"
          value={difficulty}
          // As a clicked button, so that the keys of the game do not change it
          onChange={(event) => {
            setDifficulty(event.target.value);
            event.target.blur();
          }}
        >
          {DIFFICULTIES.map(({ value, label }) => (
            <option key={value} value={value}>{label}</option>
          ))}
        </select>
      )}
      {isGameMaster && (
        <button type="button" className="btn bots-button" disabled={running.has(ADD)} onClick={handleAdd}>
          Add bot
        </button>
      )}
      {error && <span className="bots-error" role="alert">{error}</span>}
    </section>
  );
};

export default BotsPanel;
