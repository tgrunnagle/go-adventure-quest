import React, { useState, useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import WorldList from '../components/WorldList';
import { MAX_ROOM_NAME_LENGTH } from '../components/RoomSettingsDialog';
import { createWorld, failureText, joinWorld } from '../play';
import './LandingPage.css';

// The server refuses a longer player name
const MAX_PLAYER_NAME_LENGTH = 64;

const LandingPage = () => {
  const navigate = useNavigate();
  
  const [activeOption, setActiveOption] = useState(null);
  const [roomName, setRoomName] = useState('');
  const [roomCode, setRoomCode] = useState('');
  const [playerName, setPlayerName] = useState('');
  const [roomPassword, setRoomPassword] = useState('');
  const [isSpectator, setIsSpectator] = useState(false);
  const [error, setError] = useState('');
  const [isLoading, setIsLoading] = useState(false);

  const handleCreateGame = async (e) => {
    e.preventDefault();
    if (!roomName || !playerName) {
      setError('Please fill in all fields');
      return;
    }
    
    setIsLoading(true);
    setError('');
    
    try {
      navigate(await createWorld({ playerName, roomName }));
    } catch (error) {
      console.error('Error creating game:', error);
      setError(failureText(error));
      setIsLoading(false);
    }
  };

  const handleJoinGame = useCallback(async (e) => {
    e.preventDefault();
    if (!roomCode || !playerName || !roomPassword) {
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
  }, [navigate, playerName, roomCode, roomPassword, isSpectator]);

  return (
    <div className="landing-page">
      <div className="landing-header">
        <h1>Adventure Quest</h1>
        <p>Create a new world or join an existing one</p>
      </div>

      <div className="landing-content">
        <WorldList isLoading={isLoading} setIsLoading={setIsLoading} />

        <div className="options-container">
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

                {error && <div className="error">{error}</div>}
                
                <button type="submit" className="btn" disabled={isLoading}>
                  {isLoading ? 'Creating...' : 'Start Game'}
                </button>
              </form>
            )}
          </div>
          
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
        </div>
      </div>
    </div>
  );
};

export default LandingPage;
