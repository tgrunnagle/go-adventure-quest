import React, { useState, useEffect, useCallback } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import GameWrapper from '@/components/GameWrapper';
import BotsPanel from '@/components/BotsPanel';
import RoomSettingsDialog from '@/components/RoomSettingsDialog';
import GameControls from '@/components/GameControls';
import { click } from '@/click';
import { useWayBack } from '@/useWayBack';
import { renameWorld } from '@/worlds';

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
  const { wayBack, goBack, endLogin } = useWayBack();

  // Extract game parameters from URL query parameters
  const queryParams = new URLSearchParams(location.search);
  const queryRoomId = queryParams.get('roomId');
  const queryPlayerId = queryParams.get('playerId');
  const queryPlayerToken = queryParams.get('playerToken');
  const queryRoomCode = queryParams.get('roomCode');
  // The way back gives the page another player, and what is known of the one before does not count for it
  const zone = lastZone?.playerId === queryPlayerId ? lastZone : null;
  // In the address of a page that watches a training room. It counts only until the server says who has a hero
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
  
  // The address keeps the room, so that a reloaded page can go back into the world with it. Only the page does this,
  // as the player may go into another zone while the browser's Back button has brought up the lobby
  const roomId = zone?.roomId ?? queryRoomId;
  useEffect(() => {
    const params = new URLSearchParams(location.search);
    if (!roomId || params.get('roomId') === roomId) return;
    params.set('roomId', roomId);
    navigate(`${location.pathname}?${params}`, { replace: true });
  }, [roomId, location, navigate]);

  // Also while the page is in the lobby after the browser's Back button, where the game stays open
  const handleSettings = useCallback((settings) => {
    setSettings(settings);
    if (queryRoomCode && settings?.roomName) renameWorld(queryRoomCode, settings.roomName);
  }, [queryRoomCode]);

  const handleGone = (reason) => goBack(reason, { code: queryRoomCode, playerId: queryPlayerId });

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

  // The game master may rename the room, and the newest full update has the name it has now. A
  // training room has no settings, so the name of the rejoin stays
  const shownRoomName = settings?.roomName || roomName;
  
  const title = (
    <>
      <h2>World: {shownRoomName || 'Loading...'}</h2>
      {zone?.name && (
        <p>Zone: <strong>{zone.name}</strong></p>
      )}
    </>
  );

  const menu = (
    <>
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
      <button type="button" className="btn" onClick={click(() => setSettingsOpen(true))}>
        Settings
      </button>
      <BotsPanel
        roomId={queryRoomId}
        playerToken={queryPlayerToken}
        isGameMaster={Boolean(gameMaster?.isYou)}
        onLoginEnded={endLogin}
      />
      {!isSpectator && (
        <>
          <p className="controller-hint">To play with an Xbox controller, press any button on it to connect it</p>
          <details className="instructions">
            <summary>Controls</summary>
            <GameControls />
          </details>
        </>
      )}
    </>
  );

  return (
    <div className="game-container">
      <GameWrapper
        roomId={queryRoomId}
        playerId={queryPlayerId}
        playerToken={queryPlayerToken}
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
        onLoginEnded={endLogin}
        wayBack={wayBack}
        onExitGame={handleExitGame}
        title={title}
        menu={menu}
      >
        {isSpectator && (
          <div className="spectator-info">
            <p>You are spectating</p>
            {!queryTrainingMode && <p>Press <strong>M</strong> to open or close the map of the zone</p>}
            {queryTrainingMode && (
              <>
                <p><strong>Training Mode</strong> - {queryTickMultiplier}x Speed</p>
                {queryMaxGameDurationSec > 0 && <p>Max Duration: {queryMaxGameDurationSec}s</p>}
                {queryMaxKills > 0 && <p>Max Kills: {queryMaxKills}</p>}
              </>
            )}
          </div>
        )}
      </GameWrapper>

      {/* Not in the menu: closing that would hide this window, which is modal, and nothing else could be clicked */}
      {settingsOpen && (
        <RoomSettingsDialog
          roomId={queryRoomId}
          playerToken={queryPlayerToken}
          settings={settings}
          isGameMaster={Boolean(gameMaster?.isYou)}
          onClose={() => setSettingsOpen(false)}
          onLoginEnded={endLogin}
        />
      )}
    </div>
  );
};

export default GamePage;
