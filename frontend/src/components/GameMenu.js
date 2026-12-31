import React from 'react';
import { click } from '../click';
import './GameMenu.css';

// The menu of the game page. children is what the page has to say and to set in it. It stays on the page while it is
// closed, so that what is in it goes on. It is not modal, so that the player can walk and attack while it is open
const GameMenu = ({ isOpen, muted, onToggleMuted, onExit, onClose, children }) => (
  <dialog open={isOpen} className="game-menu" aria-labelledby="game-menu-title">
    <h2 id="game-menu-title">Menu</h2>
    {children}
    <div className="game-menu-actions">
      <button type="button" className="mute-button" onClick={click(onToggleMuted)}>
        {muted ? 'Unmute (M)' : 'Mute (M)'}
      </button>
      <button type="button" className="exit-button" onClick={onExit}>Exit Game</button>
      <button type="button" className="btn" onClick={click(onClose)}>Close</button>
    </div>
  </dialog>
);

export default GameMenu;
