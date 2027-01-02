import React, { useRef, useEffect, useState } from 'react';
import { click } from '../click';
import GameMenu from './GameMenu';
import HeroWindow from './HeroWindow';
import InventoryWindow from './InventoryWindow';
import TalkWindow from './TalkWindow';
import TravelWindow from './TravelWindow';
import ZoneMapWindow from './ZoneMapWindow';
import { canSignIn, INSECURE_TEXT, signIn, useLogin } from '../login';
import { useMaps } from '../useMaps';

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
  // What the top left corner always shows over the game, and what the menu has beside its buttons
  title,
  menu,
  // What else lies over the game
  children,
}) => {
  const canvasRef = useRef(null);
  // The newest onGone, for the game, which is not told of a new one
  const onGoneRef = useRef(onGone);
  useEffect(() => {
    onGoneRef.current = onGone;
  }, [onGone]);
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState(null);

  // What the player's hero has, and its level, attributes and skills, or null without one (see GameModule.js)
  const [inventory, setInventory] = useState(null);
  const [heroSheet, setHeroSheet] = useState(null);
  // The line of the conversation that it is in, or null without one
  const [talk, setTalk] = useState(null);
  // The travels that it can begin from the fire beside it, or null without one
  const [travel, setTravel] = useState(null);
  const maps = useMaps(Boolean(travel));
  // The window that is open: 'menu', 'inventory', 'hero', 'travel' or null
  const [openWindow, setOpenWindow] = useState(null);

  // The next page begins without a window, also after the browser's Back button, which leaves the game open
  useEffect(() => () => window.gameInstance?.setOpenWindow(null), []);

  // Who has no mark on the zone map, or null in a room without one (see GameModule.js)
  const [unmarked, setUnmarked] = useState(null);
  const [zoneMapOpen, setZoneMapOpen] = useState(false);
  const [zoneName, setZoneName] = useState(null);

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
          setZoneName(info.zoneName);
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
        onTalkChange: setTalk,
        onTravelChange: setTravel,
        onOpenWindowChange: setOpenWindow,
        onUnmarkedChange: setUnmarked,
        onZoneMapOpenChange: setZoneMapOpen,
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

  const toggleMenu = () => window.gameInstance?.toggleMenu();
  const toggleInventory = () => window.gameInstance?.toggleInventory();
  const toggleHero = () => window.gameInstance?.toggleHero();
  const toggleZoneMap = () => window.gameInstance?.toggleZoneMap();

  // Of both kinds, for attributes and for skills
  const freePoints = heroSheet ? heroSheet.free + heroSheet.freeSkills : 0;

  const { reason } = useLogin();
  // Why a click on "Sign in" did nothing, or could not. The text of the way back may be the reason already
  const signInError = canSignIn() ? reason : INSECURE_TEXT;

  return (
    <>
      <canvas ref={canvasRef} className="game-canvas" />

      {/* First, as the corner, the menu and the windows of the hero lie over it */}
      {unmarked && zoneMapOpen && (
        <ZoneMapWindow zoneName={zoneName} unmarked={unmarked} onClose={toggleZoneMap} />
      )}

      <div className="game-corner">
        <div className="game-title">{title}</div>
        <button type="button" className="btn" onClick={click(toggleMenu)}>Menu (Esc)</button>
        {unmarked && (
          <button type="button" className="map-button" onClick={click(toggleZoneMap)}>Map (M)</button>
        )}
        {inventory && (
          <button type="button" className="window-button" onClick={click(toggleInventory)}>Inventory (I)</button>
        )}
        {heroSheet && (
          <button type="button" className="window-button" onClick={click(toggleHero)}>
            Hero (K){freePoints > 0 && `: ${freePoints}`}
          </button>
        )}
      </div>

      {children}

      <GameMenu
        isOpen={openWindow === 'menu'}
        onExit={handleExitGame}
        onClose={toggleMenu}
      >
        {menu}
      </GameMenu>

      {inventory && openWindow === 'inventory' && (
        <InventoryWindow
          inventory={inventory}
          onEquip={(id) => window.gameInstance?.equip(id)}
          onDrop={(id) => window.gameInstance?.dropItem(id)}
          onClose={toggleInventory}
        />
      )}

      {heroSheet && openWindow === 'hero' && (
        <HeroWindow
          sheet={heroSheet}
          onRaise={(id, points) => window.gameInstance?.raiseAttribute(id, points)}
          onLower={(id) => window.gameInstance?.lowerAttribute(id)}
          onReset={() => window.gameInstance?.resetAttributes()}
          onLearn={(id) => window.gameInstance?.learnSkill(id)}
          onUnlearn={(id) => window.gameInstance?.unlearnSkill(id)}
          onAssign={(id, slot) => window.gameInstance?.assignSlot(id, slot)}
          onResetSkills={() => window.gameInstance?.resetSkills()}
          onClose={toggleHero}
        />
      )}

      {travel && openWindow === 'travel' && (
        <TravelWindow
          travel={travel}
          maps={maps}
          onTravel={(id) => window.gameInstance?.travelTo(id)}
          onClose={() => window.gameInstance?.toggleTravel()}
        />
      )}

      <TalkWindow
        talk={talk}
        onChoose={(index) => window.gameInstance?.choose(index)}
        onLeave={() => window.gameInstance?.leaveTalk()}
      />

      <div className="game-messages">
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
      </div>
    </>
  );
};

export default GameWrapper;
