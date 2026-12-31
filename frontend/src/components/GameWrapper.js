import React, { useRef, useEffect, useState } from 'react';
import { click } from './click';
import HeroWindow from './HeroWindow';
import InventoryWindow from './InventoryWindow';
import { canSignIn, INSECURE_TEXT, signIn, useLogin } from '../login';

const GameWrapper = ({
  roomId,
  playerId,
  playerToken,
  canvasSizeX,
  canvasSizeY,
  setPlayerName,
  setRoomName,
  setRoomCode,
  setRoomPassword,
  // Called with { playerId, roomId, name }: the room that the player is in and the name of its zone, which change when
  // it goes into another one
  setZone,
  setGameMaster,
  setIsSpectator,
  setSettings,
  // Called with the reason once the server does not know the room or the player any more
  onGone,
  // Called with the reason once only a new sign-in can go on with the game. Must not change
  onLoginEnded,
  // What to show of the way back into the world, or null (see useWayBack.js)
  wayBack,
  onExitGame,
}) => {
  const canvasRef = useRef(null);
  // The newest onGone, for the game, which is not told of a new one
  const onGoneRef = useRef(onGone);
  useEffect(() => {
    onGoneRef.current = onGone;
  }, [onGone]);
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState(null);
  const [muted, setMuted] = useState(() => Boolean(window.gameInstance?.isMuted()));

  // What the player's hero has, and its level and attributes, or null without one (see GameModule.js)
  const [inventory, setInventory] = useState(null);
  const [heroSheet, setHeroSheet] = useState(null);
  // Which window of the hero is open: 'inventory', 'hero' or null
  const [openWindow, setOpenWindow] = useState(null);

  // Initialize the game
  useEffect(() => {
    if (!canvasRef.current) return;

    if (!roomId || !playerId || !playerToken || !canvasSizeX || !canvasSizeY) {
      setError('Missing required parameters');
      return;
    }

    if (!window.gameInstance) {
      setError('Game instance not found');
      return;
    }

    window.gameInstance.initGame(
      canvasRef.current,
      roomId,
      playerId,
      playerToken,
      canvasSizeX,
      canvasSizeY,
      {
        onConnectionChange: (isConnected) => {
          setConnected(isConnected);
        },
        onGameInfoChange: (info) => {
          setRoomName && setRoomName(info.roomName);
          setRoomCode && setRoomCode(info.roomCode);
          setRoomPassword && setRoomPassword(info.roomPassword);
          setPlayerName && setPlayerName(info.playerName);
          setZone && setZone({ playerId: info.playerId, roomId: info.roomId, name: info.zoneName });
        },
        onGameMasterChange: (gameMaster) => {
          setGameMaster && setGameMaster(gameMaster);
        },
        onSpectatorChange: (spectates) => {
          setIsSpectator && setIsSpectator(spectates);
        },
        onSettingsChange: (settings) => {
          setSettings && setSettings(settings);
        },
        onInventoryChange: setInventory,
        onHeroSheetChange: setHeroSheet,
        onWindowChange: setOpenWindow,
        onMutedChange: (isMuted) => {
          setMuted(isMuted);
        },
        onError: (errorMessage) => {
          setError(errorMessage);
        },
        onGone: (reason) => onGoneRef.current?.(reason),
        onLoginEnded
      }
    );

    // Clean up on unmount
    return () => { };
  }, [
    canvasSizeX,
    canvasSizeY,
    roomId,
    playerId,
    playerToken,
    canvasRef,
    setConnected,
    setPlayerName,
    setRoomName,
    setRoomCode,
    setRoomPassword,
    setZone,
    setGameMaster,
    setIsSpectator,
    setSettings,
    setMuted,
    setError,
    onLoginEnded
  ]);

  // Handle exit game
  const handleExitGame = () => {
    if (window.gameInstance) {
      window.gameInstance.exitGame();
    }

    setRoomName && setRoomName(null);
    setRoomCode && setRoomCode(null);
    setRoomPassword && setRoomPassword(null);
    setPlayerName && setPlayerName(null);
    setGameMaster && setGameMaster(null);
    setIsSpectator && setIsSpectator(null);
    setSettings && setSettings(null);
    if (onExitGame) {
      onExitGame();
    }
  };

  const toggleWindow = (name) => window.gameInstance?.toggleWindow(name);

  const { reason } = useLogin();
  // Why a click on "Sign in" did nothing, or could not. The text of the way back may be the reason already
  const signInError = canSignIn() ? reason : INSECURE_TEXT;

  return (
    <div className="game-wrapper">
      {wayBack && (
        <div className={wayBack.isOver ? 'error-message way-back' : 'connection-status way-back'} role="status">
          {wayBack.text}
          {wayBack.needsLogin && signInError && signInError !== wayBack.text && ` (${signInError})`}
          {wayBack.needsLogin && (
            <button type="button" className="btn" disabled={!canSignIn()} onClick={() => signIn(window.location.pathname + window.location.search)}>Sign in</button>
          )}
          {wayBack.isOver && (
            <button type="button" className="btn" onClick={handleExitGame}>Back to the lobby</button>
          )}
        </div>
      )}

      {error && !wayBack && (
        <div className="error-message">
          Error: {error}
        </div>
      )}

      {!connected && !wayBack && (
        <div className="connection-status">
          Connecting to server...
        </div>
      )}

      <canvas
        ref={canvasRef}
        className="game-canvas"
        style={{ '--canvas-aspect': canvasSizeX / canvasSizeY }}
      />

      {inventory && openWindow === 'inventory' && (
        <InventoryWindow
          inventory={inventory}
          onEquip={(id) => window.gameInstance?.equip(id)}
          onDrop={(id) => window.gameInstance?.dropItem(id)}
          onClose={() => toggleWindow('inventory')}
        />
      )}

      {heroSheet && openWindow === 'hero' && (
        <HeroWindow
          sheet={heroSheet}
          onRaise={(id, points) => window.gameInstance?.raiseAttribute(id, points)}
          onLower={(id) => window.gameInstance?.lowerAttribute(id)}
          onReset={() => window.gameInstance?.resetAttributes()}
          onClose={() => toggleWindow('hero')}
        />
      )}

      <div className="game-controls">
        <button onClick={() => window.gameInstance?.toggleMuted()} className="mute-button">
          {muted ? 'Unmute (M)' : 'Mute (M)'}
        </button>
        {inventory && (
          <button onClick={click(() => toggleWindow('inventory'))} className="window-button">
            Inventory (I)
          </button>
        )}
        {heroSheet && (
          <button onClick={click(() => toggleWindow('hero'))} className="window-button">
            Hero (K){heroSheet.free > 0 && `: ${heroSheet.free}`}
          </button>
        )}
        <button onClick={handleExitGame} className="exit-button">
          Exit Game
        </button>
      </div>
    </div>
  );
};

export default GameWrapper;
