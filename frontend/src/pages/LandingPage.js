import React, { useState, useCallback, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { getMaps } from '../Api';
import MapPreview from '../components/MapPreview';
import SignInCard from '../components/SignInCard';
import WorldList from '../components/WorldList';
import { MAX_ROOM_NAME_LENGTH } from '../components/RoomSettingsDialog';
import { isLoginOn, signOut, useLogin } from '../login';
import { createWorld, failureText, joinWorld } from '../play';
import './LandingPage.css';

// The server refuses a longer player name
const MAX_PLAYER_NAME_LENGTH = 64;

// The waits before the second and the third try of a failed load of the maps
const MAP_LOAD_RETRY_DELAYS_MS = [1000, 2000];

// A 4xx is the server's answer, which a retry would not change. A timeout, a network error and
// a 5xx may pass, so those are tried again
const isClientError = (error) => {
  const status = error.response?.status;
  return status >= 400 && status < 500;
};

// Where the load of the maps stands
const MAPS_LOADING = 'loading';
const MAPS_FAILED = 'failed';
const MAPS_READY = 'ready';

// What the lobby offers who may play: anybody, or with login the account that signed in, whose name the player gets
const Lobby = ({ account }) => {
  const navigate = useNavigate();
  
  const [activeOption, setActiveOption] = useState(null);
  const [roomName, setRoomName] = useState('');
  const [roomCode, setRoomCode] = useState('');
  const [playerName, setPlayerName] = useState('');
  const [roomPassword, setRoomPassword] = useState('');
  const [isSpectator, setIsSpectator] = useState(false);
  const [error, setError] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const [maps, setMaps] = useState([]);
  const [selectedMap, setSelectedMap] = useState('');
  // Kept apart from error, the forms' own, which they set and clear
  const [mapsStatus, setMapsStatus] = useState(MAPS_LOADING);
  // Counts the presses of Retry, each of which loads the maps again
  const [mapLoads, setMapLoads] = useState(0);
  const previewedMap = activeOption === 'create' ? maps.find(map => map.type === selectedMap) : undefined;

  useEffect(() => {
    // Leaving the page cancels a retry that is waiting, and drops the answer of a try under way
    let cancelled = false;
    let retryTimer;

    const loadMaps = async (tries) => {
      try {
        const maps = await getMaps();
        if (cancelled) return;
        setMaps(maps);
        if (maps.length > 0) {
          setSelectedMap(maps[0].type);
        }
        setMapsStatus(MAPS_READY);
      } catch (error) {
        if (cancelled) return;
        console.error('Error loading maps:', error);
        if (tries <= MAP_LOAD_RETRY_DELAYS_MS.length && !isClientError(error)) {
          retryTimer = setTimeout(() => loadMaps(tries + 1), MAP_LOAD_RETRY_DELAYS_MS[tries - 1]);
          return;
        }
        setMapsStatus(MAPS_FAILED);
      }
    };

    loadMaps(1);
    return () => {
      cancelled = true;
      clearTimeout(retryTimer);
    };
  }, [mapLoads]);

  const retryMapLoad = () => {
    setMapsStatus(MAPS_LOADING);
    setMapLoads(loads => loads + 1);
  };

  const handleCreateGame = async (e) => {
    e.preventDefault();
    if (!roomName || !(account || playerName) || !selectedMap) {
      setError('Please fill in all fields');
      return;
    }
    
    setIsLoading(true);
    setError('');
    
    try {
      navigate(await createWorld({ playerName, roomName, mapType: selectedMap }));
    } catch (error) {
      console.error('Error creating game:', error);
      setError(failureText(error));
      setIsLoading(false);
    }
  };

  const handleJoinGame = useCallback(async (e) => {
    e.preventDefault();
    if (!roomCode || !(account || playerName) || !roomPassword) {
      setError('Please fill in all fields');
      return;
    }
    
    setIsLoading(true);
    setError('');
    
    try {
      navigate(await joinWorld({ playerName, code: roomCode, password: roomPassword, isSpectator }));
    } catch (error) {
      console.error('Error joining game:', error);
      setError(failureText(error));
      setIsLoading(false);
    }
  }, [navigate, account, playerName, roomCode, roomPassword, isSpectator]);

  return (
      <div className="landing-content">
        {account && (
          <div className="account">
            <span>Signed in as <strong>{account.name || 'an account without a username'}</strong></span>
            <button type="button" className="btn" disabled={isLoading} onClick={signOut}>Sign out</button>
          </div>
        )}
        <WorldList maps={maps} isLoading={isLoading} setIsLoading={setIsLoading} />

        <div className={previewedMap ? 'options-container options-aligned' : 'options-container'}>
          <div className="option-card">
            <h2>Create World</h2>
            <p>Start a new world that others can join</p>
            {activeOption !== 'create' && (
              <button 
                className="btn" 
                onClick={() => setActiveOption('create')}
              >
                Create New World
              </button>
            )}
            
            {activeOption === 'create' && (
              <form className="form" onSubmit={handleCreateGame}>
                <div className="form-group">
                  <label htmlFor="create-room-name">World Name</label>
                  <input
                    id="create-room-name"
                    type="text"
                    value={roomName}
                    onChange={(e) => setRoomName(e.target.value)}
                    placeholder="Enter world name"
                    maxLength={MAX_ROOM_NAME_LENGTH}
                    required
                    disabled={isLoading}
                  />
                </div>
                
                {!account && (
                  <div className="form-group">
                    <label htmlFor="create-player-name">Your Name</label>
                    <input
                      id="create-player-name"
                      type="text"
                      value={playerName}
                      onChange={(e) => setPlayerName(e.target.value)}
                      placeholder="Enter your name"
                      maxLength={MAX_PLAYER_NAME_LENGTH}
                      required
                      disabled={isLoading}
                    />
                  </div>
                )}

                <div className="form-group">
                  <label htmlFor="map-select">Select Map</label>
                  <select
                    id="map-select"
                    value={selectedMap}
                    onChange={(e) => setSelectedMap(e.target.value)}
                    required
                    disabled={isLoading || mapsStatus !== MAPS_READY}
                  >
                    {mapsStatus === MAPS_LOADING && <option value="">Loading maps...</option>}
                    {maps.map(map => (
                      <option key={map.type} value={map.type}>
                        {map.name}
                      </option>
                    ))}
                  </select>
                  {mapsStatus === MAPS_FAILED && (
                    <div className="error map-load-error">
                      <span>Failed to load maps</span>
                      <button type="button" className="btn" onClick={retryMapLoad}>
                        Retry
                      </button>
                    </div>
                  )}
                </div>

                {error && <div className="error">{error}</div>}
                
                <button type="submit" className="btn" disabled={isLoading}>
                  {isLoading ? 'Creating...' : 'Start Game'}
                </button>
              </form>
            )}
          </div>
          
          {/* The map's card goes under the one to join, and the column lines up with the card to create */}
          <div className="options-column">
            <div className="option-card">
              <h2>Join World</h2>
              <p>Join an existing world with a password</p>
              {activeOption !== 'join' && (
                <button 
                  className="btn" 
                  onClick={() => setActiveOption('join')}
                >
                  Join Existing World
                </button>
              )}
              
              {activeOption === 'join' && (
                <form className="form" onSubmit={handleJoinGame}>
                  <div className="form-group">
                    <label htmlFor="join-room-code">World Code</label>
                    <input
                      id="join-room-code"
                      type="text"
                      value={roomCode}
                      onChange={(e) => setRoomCode(e.target.value)}
                      placeholder="Enter world code"
                      required
                      disabled={isLoading}
                    />
                  </div>
                  
                  <div className="form-group">
                    <label htmlFor="room-password">World Password</label>
                    <input
                      id="room-password"
                      type="text"
                      value={roomPassword}
                      onChange={(e) => setRoomPassword(e.target.value)}
                      placeholder="Enter world password"
                      required
                      disabled={isLoading}
                    />
                  </div>

                  {!account && (
                    <div className="form-group">
                      <label htmlFor="join-player-name">Your Name</label>
                      <input
                        id="join-player-name"
                        type="text"
                        value={playerName}
                        onChange={(e) => setPlayerName(e.target.value)}
                        placeholder="Enter your name"
                        maxLength={MAX_PLAYER_NAME_LENGTH}
                        required
                        disabled={isLoading}
                      />
                    </div>
                  )}

                  <div className="form-group">
                    <label className="checkbox-label">
                      <input
                        type="checkbox"
                        checked={isSpectator}
                        onChange={(e) => setIsSpectator(e.target.checked)}
                        disabled={isLoading}
                      />
                      Join as spectator
                    </label>
                  </div>
                  
                  {error && <div className="error">{error}</div>}
                  
                  <button type="submit" className="btn" disabled={isLoading}>
                    {isLoading ? 'Joining...' : 'Join World'}
                  </button>
                </form>
              )}
            </div>

            {previewedMap && (
              <div className="option-card map-card">
                <h2>Map Preview</h2>
                <MapPreview map={previewedMap} />
              </div>
            )}
          </div>
        </div>
      </div>
  );
};

const LandingPage = () => {
  const { isLoading, account } = useLogin();
  return (
    <div className="landing-page">
      <div className="landing-header">
        <h1>Adventure Quest</h1>
        <p>Create a new world or join an existing one</p>
      </div>
      {!isLoading && (isLoginOn && !account ? <SignInCard /> : <Lobby account={account} />)}
    </div>
  );
};

export default LandingPage;
