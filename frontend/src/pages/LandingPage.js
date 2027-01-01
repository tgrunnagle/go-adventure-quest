import React, { useState, useCallback, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import SignInCard from '../components/SignInCard';
import WorldList from '../components/WorldList';
import { MAX_ROOM_NAME_LENGTH } from '../components/RoomSettingsDialog';
import { isLoginOn, signOut, useLogin } from '../login';
import { createWorld, failureText, joinWorld } from '../play';
import { useWorlds } from '../worlds';
import './LandingPage.css';

// The server refuses a longer player name
const MAX_PLAYER_NAME_LENGTH = 64;

// What the lobby offers who may play: anybody, or with login the account that signed in, whose name the player gets. It is
// a menu, or one of its two forms in place of it
const Lobby = ({ account }) => {
  const navigate = useNavigate();
  const hasWorlds = useWorlds().length > 0;

  // The open form, 'create' or 'join', or null for the menu
  const [openForm, setOpenForm] = useState(null);
  // The form that was open before the menu, whose button then gets the focus
  const [lastForm, setLastForm] = useState(null);
  const [roomName, setRoomName] = useState('');
  const [roomCode, setRoomCode] = useState('');
  const [playerName, setPlayerName] = useState('');
  const [roomPassword, setRoomPassword] = useState('');
  const [error, setError] = useState('');
  const [isLoading, setIsLoading] = useState(false);

  const handleCreateGame = async (e) => {
    e.preventDefault();
    if (!roomName || !(account || playerName)) {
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
    if (!roomCode || !(account || playerName) || !roomPassword) {
      setError('Please fill in all fields');
      return;
    }
    
    setIsLoading(true);
    setError('');
    
    try {
      navigate(await joinWorld({ playerName, code: roomCode, password: roomPassword }));
    } catch (error) {
      console.error('Error joining game:', error);
      setError(failureText(error));
      setIsLoading(false);
    }
  }, [navigate, account, playerName, roomCode, roomPassword]);

  const open = (form) => {
    setError('');
    setOpenForm(form);
  };

  const goBack = useCallback(() => {
    setError('');
    setLastForm(openForm);
    setOpenForm(null);
  }, [openForm]);

  // Escape goes back wherever the focus is, but not while the form is being sent
  useEffect(() => {
    if (!openForm || isLoading) return undefined;
    const handleKeyDown = (event) => {
      if (event.key === 'Escape' && !event.isComposing) goBack();
    };
    document.addEventListener('keydown', handleKeyDown);
    return () => document.removeEventListener('keydown', handleKeyDown);
  }, [openForm, isLoading, goBack]);

  const backButton = <button type="button" className="btn secondary" disabled={isLoading} onClick={goBack}>Back</button>;

  return (
    <>
      {account && (
        <div className="account">
          <span>Signed in as <strong>{account.name || 'an account without a username'}</strong></span>
          <button type="button" className="btn secondary" disabled={isLoading} onClick={signOut}>Sign out</button>
        </div>
      )}
      <div className="landing-content">
        {!openForm && (
          <>
            <WorldList isLoading={isLoading} setIsLoading={setIsLoading} />
            <button type="button" className={hasWorlds ? 'btn secondary' : 'btn main-button'} disabled={isLoading}
              autoFocus={lastForm === 'create'} onClick={() => open('create')}>
              Create New World
            </button>
            <button type="button" className="btn secondary" disabled={isLoading}
              autoFocus={lastForm === 'join'} onClick={() => open('join')}>
              Join Existing World
            </button>
          </>
        )}

        {openForm === 'create' && (
          <div className="option-card">
            <h2>Create World</h2>
            <p>Start a new world that others can join</p>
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
                  autoFocus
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

              {error && <div className="error">{error}</div>}

              <button type="submit" className="btn" disabled={isLoading}>
                {isLoading ? 'Creating...' : 'Start Game'}
              </button>
            </form>
            {backButton}
          </div>
        )}

        {openForm === 'join' && (
          <div className="option-card">
            <h2>Join World</h2>
            <p>Join an existing world with a password</p>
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
                  autoFocus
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

              {error && <div className="error">{error}</div>}

              <button type="submit" className="btn" disabled={isLoading}>
                {isLoading ? 'Joining...' : 'Join World'}
              </button>
            </form>
            {backButton}
          </div>
        )}
      </div>
    </>
  );
};

const LandingPage = () => {
  const { isLoading, account } = useLogin();
  return (
    <div className="landing-page">
      <div className="landing-header">
        <h1>Adventure Quest</h1>
      </div>
      {!isLoading && (isLoginOn && !account ? <SignInCard /> : <Lobby account={account} />)}
    </div>
  );
};

export default LandingPage;
