import React, { useState, useEffect, useLayoutEffect, useCallback, useRef } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import GameWrapper, { NO_ROOM_STATE } from '@/components/GameWrapper';
import BotsPanel from '@/components/BotsPanel';
import TeamsPanel from '@/components/TeamsPanel';
import RoomSettingsDialog from '@/components/RoomSettingsDialog';
import { getMaps, pauseMatch, resumeMatch } from '@/Api';

// Keeps --reserved-height on the container at the height that the page takes besides the
// canvas, with the controls list closed, so that App.css can size the canvas to fit the window
// without a scroll bar. Opening the list scrolls the page rather than shrinking the canvas.
const useReservedHeight = (containerRef) => {
  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;

    const measure = () => {
      const canvas = container.querySelector('.game-canvas');
      const last = container.lastElementChild;
      if (!canvas || !last) return;
      const style = getComputedStyle(container);
      let height = last.getBoundingClientRect().bottom - container.getBoundingClientRect().top
        + parseFloat(style.paddingBottom) - canvas.getBoundingClientRect().height;
      const details = container.querySelector('details.instructions');
      if (details?.open) {
        const summary = details.querySelector('summary');
        const closed = summary.offsetHeight + details.offsetHeight - details.clientHeight;
        height -= details.offsetHeight - closed;
      }
      container.style.setProperty('--reserved-height', `${Math.ceil(height)}px`);
    };

    measure();
    const observer = new ResizeObserver(measure);
    for (const child of container.children) observer.observe(child);
    window.addEventListener('resize', measure);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, [containerRef]);
};

const GamePage = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const [playerName, setPlayerName] = useState('');
  const [roomName, setRoomName] = useState('');
  const [roomCode, setRoomCode] = useState('');
  const [roomPassword, setRoomPassword] = useState('');
  // Who may manage the room's bots, as { id, name, isYou }, or null when the room has none
  const [gameMaster, setGameMaster] = useState(null);
  // Whether this person spectates, from the newest full update, or null before the first one
  const [spectates, setSpectates] = useState(null);
  // The players of a match room with teams, as [{ playerId, name, team }], or null without teams
  const [teams, setTeams] = useState(null);
  // The room's settings from the newest full update, those that wait for the next round and the
  // phase of its match, each null without one, as in a training room, while nothing waits and in
  // free play
  const [roomState, setRoomState] = useState(NO_ROOM_STATE);
  const [settingsOpen, setSettingsOpen] = useState(false);
  // The server's maps, for the map choice of the window of settings
  const [maps, setMaps] = useState([]);
  const containerRef = useRef(null);
  useReservedHeight(containerRef);

  // Extract game parameters from URL query parameters
  const queryParams = new URLSearchParams(location.search);
  const queryRoomId = queryParams.get('roomId');
  const queryPlayerId = queryParams.get('playerId');
  const queryPlayerToken = queryParams.get('playerToken');
  // The role at the join, which counts only until the server says what it is now
  const queryIsSpectator = queryParams.get('isSpectator') === 'true';
  const isSpectator = spectates ?? queryIsSpectator;
  const queryCanvasSizeX = parseInt(queryParams.get('canvasSizeX'), 10);
  const queryCanvasSizeY = parseInt(queryParams.get('canvasSizeY'), 10);
  // Training mode parameters
  const queryTrainingMode = queryParams.get('trainingMode') === 'true';
  const queryTickMultiplier = parseFloat(queryParams.get('tickMultiplier')) || 1.0;
  const queryMaxGameDurationSec = parseInt(queryParams.get('maxGameDurationSec'), 10) || 0;
  const queryMaxKills = parseInt(queryParams.get('maxKills'), 10) || 0;
  
  // Redirect to home if missing required parameters
  useEffect(() => {
    if (!queryRoomId || !queryPlayerId || !queryPlayerToken || !queryCanvasSizeX || !queryCanvasSizeY) {
      navigate('/');
    }
  }, [queryRoomId, queryPlayerId, queryPlayerToken, queryCanvasSizeX, queryCanvasSizeY, navigate]);
  
  // The maps, for the map choice of the window of settings, once it opens: most players never
  // open it. A failed load is tried again at the next opening
  useEffect(() => {
    if (!settingsOpen || maps.length > 0) return;
    getMaps().then(setMaps).catch((error) => console.error('Error loading maps:', error));
  }, [settingsOpen, maps.length]);

  // Pauses at the end of a match and opens the window of settings ('pause'), or resumes during the
  // pause and closes it ('resume'): for O, which the game passes on only for the game master, and
  // for the window's Resume button
  const handlePauseAction = useCallback(async (action) => {
    try {
      if (action === 'pause') {
        await pauseMatch(queryRoomId, queryPlayerToken);
        setSettingsOpen(true);
      } else {
        await resumeMatch(queryRoomId, queryPlayerToken);
        setSettingsOpen(false);
      }
    } catch (error) {
      console.error(`Error on ${action}:`, error);
    }
  }, [queryRoomId, queryPlayerToken]);

  // Handle exit game
  const handleExitGame = useCallback(() => {
    setRoomName && setRoomName(null);
    setRoomCode && setRoomCode(null);
    setRoomPassword && setRoomPassword(null);
    setPlayerName && setPlayerName(null);
    setGameMaster(null);
    setSpectates(null);
    setTeams(null);
    setSettingsOpen(false);
    navigate('/');
  }, [navigate]);

  
  if (!queryRoomId || !queryPlayerId || !queryPlayerToken) {
    return null; // Don't render anything if redirecting
  }

  // A training room has no settings, and in it nobody switches between playing and spectating
  const canSwitchRole = Boolean(roomState.settings);
  // The game master may rename the room, and the newest full update has the name it has now. A
  // training room has no settings, so the name of the rejoin stays
  const shownRoomName = roomState.settings?.roomName || roomName;
  
  return (
    <div className="game-container" ref={containerRef}>
      <div className="game-info">
        <div>
          <h2>Game Room: {shownRoomName || 'Loading...'}</h2>
          {playerName && (
            <p>Player Name: <strong>{playerName}</strong></p>
          )}
          {roomCode && (
            <p>Room Code: <strong>{roomCode}</strong></p>
          )}
          {roomPassword && (
            <p>Password: <strong>{roomPassword}</strong></p>
          )}
          {gameMaster && (gameMaster.isYou || gameMaster.name) && (
            <p>Game master: <strong>{gameMaster.isYou ? 'you' : gameMaster.name}</strong></p>
          )}
        </div>
        {roomState.settings && (
          <div className="room-settings">
            <button type="button" className="btn" onClick={() => setSettingsOpen(true)}>
              Settings
            </button>
            {roomState.pendingSettings && (
              <p className="settings-pending" role="status">Settings change next round</p>
            )}
            {settingsOpen && (
              <RoomSettingsDialog
                roomId={queryRoomId}
                playerToken={queryPlayerToken}
                settings={roomState.settings}
                pendingSettings={roomState.pendingSettings}
                phase={roomState.phase}
                isGameMaster={Boolean(gameMaster?.isYou)}
                maps={maps}
                onResume={() => handlePauseAction('resume')}
                onClose={() => setSettingsOpen(false)}
              />
            )}
          </div>
        )}
        <BotsPanel
          roomId={queryRoomId}
          playerToken={queryPlayerToken}
          isGameMaster={Boolean(gameMaster?.isYou)}
        />
        {teams && (
          <TeamsPanel
            roomId={queryRoomId}
            playerToken={queryPlayerToken}
            teams={teams}
            isGameMaster={Boolean(gameMaster?.isYou)}
          />
        )}
      </div>
      
      <GameWrapper
        roomId={queryRoomId}
        playerId={queryPlayerId}
        playerToken={queryPlayerToken}
        isSpectator={isSpectator}
        canSwitchRole={canSwitchRole}
        canvasSizeX={queryCanvasSizeX}
        canvasSizeY={queryCanvasSizeY}
        setPlayerName={setPlayerName}
        setRoomName={setRoomName}
        setRoomCode={setRoomCode}
        setRoomPassword={setRoomPassword}
        setGameMaster={setGameMaster}
        setIsSpectator={setSpectates}
        setTeams={setTeams}
        setRoomState={setRoomState}
        onPauseKey={handlePauseAction}
        onExitGame={handleExitGame}
      />
      
      <div className="controls">
        {!isSpectator && (
          <p className="controller-hint">To play with an Xbox controller, press any button on it to connect it</p>
        )}
        {!isSpectator && (
          <details className="instructions">
            <summary>Controls</summary>
            <p><strong>A</strong> and <strong>D</strong> to move, <strong>W</strong> to jump, <strong>S</strong> to fall fast</p>
            <p><strong>Space</strong> to dash towards the held keys, or along your aim with none held</p>
            <p><strong>W</strong> in the air beside a wall to kick off it, also after your last jump or dash, but not twice in a row on the same side</p>
            <p>Land on another player from above to kill it and bounce off</p>
            <p>Click, hold, and release left mouse button to shoot arrows</p>
            <p>Right click catches an arrow, or cancels a shot while drawing</p>
            <p>Don't forget to pick up grounded arrows if you run out: they vanish after 15 seconds</p>
            <p>In a match of two teams, press <strong>T</strong> to switch teams before a round, between rounds or while the game master pauses</p>
            <p>The game master moves a player or a bot to the other team with <strong>Switch team</strong> in the Teams section, before a round, between rounds or during the pause</p>
            <p>The game master presses <strong>O</strong> at the end of a match to change the settings before the next one, and <strong>O</strong> again to go on</p>
            <p>Click <strong>Spectate</strong> to watch without playing, and <strong>Play</strong> to come back</p>
            <p>Press <strong>M</strong> to mute or unmute the sound</p>
            <p>With an Xbox controller:</p>
            <p><strong>Left stick</strong> or <strong>D-pad</strong> to move, up to jump, and down to fall fast</p>
            <p><strong>A</strong> also jumps, <strong>LB</strong> or <strong>X</strong> to dash</p>
            <p><strong>Right stick</strong> to aim, hold and release <strong>RT</strong> to shoot arrows</p>
            <p><strong>LT</strong> or <strong>B</strong> catches an arrow, or cancels a shot while drawing</p>
            <p><strong>View</strong> switches teams, as <strong>T</strong> does</p>
          </details>
        )}
        {isSpectator && (
          <div className="spectator-instructions">
            <p>You are spectating</p>
            {canSwitchRole && <p>Click <strong>Play</strong> to join the game as a player</p>}
            <p>Press <strong>M</strong> to mute or unmute the sound</p>
            {queryTrainingMode && (
              <div className="training-mode-info">
                <p><strong>Training Mode</strong> - {queryTickMultiplier}x Speed</p>
                {queryMaxGameDurationSec > 0 && <p>Max Duration: {queryMaxGameDurationSec}s</p>}
                {queryMaxKills > 0 && <p>Max Kills: {queryMaxKills}</p>}
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
};

export default GamePage;
