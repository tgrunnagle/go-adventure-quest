import React, { useState, useEffect, useLayoutEffect, useCallback, useRef } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import GameWrapper from '@/components/GameWrapper';
import BotsPanel from '@/components/BotsPanel';
import RoomSettingsDialog from '@/components/RoomSettingsDialog';
import GameControls from '@/components/GameControls';
import { useWayBack } from '@/useWayBack';
import { renameWorld } from '@/worlds';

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
  // Where the server last said that a player is, as { playerId, roomId, name } with the name of the zone, or null
  const [lastZone, setLastZone] = useState(null);
  // Who may manage the room's bots, as { id, name, isYou }, or null when the room has none
  const [gameMaster, setGameMaster] = useState(null);
  // Whether this person spectates, from the newest full update, or null before the first one
  const [spectates, setSpectates] = useState(null);
  // The room's settings from the newest full update, or null without any, as in a training room
  const [settings, setSettings] = useState(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const { wayBack, goBack } = useWayBack();
  const containerRef = useRef(null);
  useReservedHeight(containerRef);

  // Extract game parameters from URL query parameters
  const queryParams = new URLSearchParams(location.search);
  const queryRoomId = queryParams.get('roomId');
  const queryPlayerId = queryParams.get('playerId');
  const queryPlayerToken = queryParams.get('playerToken');
  const queryRoomCode = queryParams.get('roomCode');
  // The way back gives the page another player, and what is known of the one before does not count for it
  const zone = lastZone?.playerId === queryPlayerId ? lastZone : null;
  // The last role that the page knows of, which counts only until the server says what it is now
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
  
  // The address keeps the role and the room, so that a reloaded page can go back into the world with them. Only the
  // page does this, as the player may go into another zone while the browser's Back button has brought up the lobby
  const role = String(isSpectator);
  const roomId = zone?.roomId ?? queryRoomId;
  useEffect(() => {
    const params = new URLSearchParams(location.search);
    if (!roomId || (params.get('isSpectator') === role && params.get('roomId') === roomId)) return;
    params.set('isSpectator', role);
    params.set('roomId', roomId);
    navigate(`${location.pathname}?${params}`, { replace: true });
  }, [role, roomId, location, navigate]);

  // Also while the page is in the lobby after the browser's Back button, where the game stays open
  const handleSettings = useCallback((settings) => {
    setSettings(settings);
    if (queryRoomCode && settings?.roomName) renameWorld(queryRoomCode, settings.roomName);
  }, [queryRoomCode]);

  const handleGone = (reason) => goBack(reason, { code: queryRoomCode, playerId: queryPlayerId, isSpectator });

  // Handle exit game
  const handleExitGame = useCallback(() => {
    setRoomName && setRoomName(null);
    setRoomCode && setRoomCode(null);
    setRoomPassword && setRoomPassword(null);
    setPlayerName && setPlayerName(null);
    setGameMaster(null);
    setSpectates(null);
    setLastZone(null);
    setSettingsOpen(false);
    // In place of the game's address, so that the Back button does not lead back into a game that was left
    navigate('/', { replace: true });
  }, [navigate]);

  
  if (!queryRoomId || !queryPlayerId || !queryPlayerToken) {
    return null; // Don't render anything if redirecting
  }

  // A training room has no settings, and in it nobody switches between playing and spectating
  const canSwitchRole = Boolean(settings);
  // The game master may rename the room, and the newest full update has the name it has now. A
  // training room has no settings, so the name of the rejoin stays
  const shownRoomName = settings?.roomName || roomName;
  
  return (
    <div className="game-container" ref={containerRef}>
      <div className="game-info">
        <div>
          <h2>World: {shownRoomName || 'Loading...'}</h2>
          {zone?.name && (
            <p>Zone: <strong>{zone.name}</strong></p>
          )}
          {playerName && (
            <p>Player Name: <strong>{playerName}</strong></p>
          )}
          {roomCode && (
            <p>World Code: <strong>{roomCode}</strong></p>
          )}
          {roomPassword && (
            <p>Password: <strong>{roomPassword}</strong></p>
          )}
          {gameMaster && (gameMaster.isYou || gameMaster.name) && (
            <p>Game master: <strong>{gameMaster.isYou ? 'you' : gameMaster.name}</strong></p>
          )}
        </div>
        {settings && (
          <div className="room-settings">
            <button type="button" className="btn" onClick={() => setSettingsOpen(true)}>
              Settings
            </button>
            {settingsOpen && (
              <RoomSettingsDialog
                roomId={queryRoomId}
                playerToken={queryPlayerToken}
                settings={settings}
                isGameMaster={Boolean(gameMaster?.isYou)}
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
        setZone={setLastZone}
        setGameMaster={setGameMaster}
        setIsSpectator={setSpectates}
        setSettings={handleSettings}
        onGone={handleGone}
        wayBack={wayBack}
        onExitGame={handleExitGame}
      />
      
      <div className="controls">
        {!isSpectator && (
          <p className="controller-hint">To play with an Xbox controller, press any button on it to connect it</p>
        )}
        {!isSpectator && (
          <details className="instructions">
            <summary>Controls</summary>
            <GameControls />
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
