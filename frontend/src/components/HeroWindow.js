import React from 'react';
import { click } from './click';
import './HeroWindows.css';

const RAISES = [1, 5];

// A window beside the room with the level and the attributes of the player's hero. It is not modal, as the inventory.
// sheet is { level, free, attributes } (see heroSheet in Progression.js). onRaise gets the ID of an attribute and how many
// points to spend on it, at most
const HeroWindow = ({ sheet, onRaise, onLower, onReset, onClose }) => (
  <dialog open className="game-window hero-window" aria-labelledby="hero-title">
    <h2 id="hero-title">Hero</h2>
    <p>Level {sheet.level}, {sheet.free} free {sheet.free === 1 ? 'point' : 'points'}</p>
    <ul>
      {sheet.attributes.map(({ id, name, value, points, gives }) => (
        <li key={id}>
          <span>
            <strong>{name} {value}</strong>
            {gives !== null && <small>{gives}</small>}
          </span>
          {RAISES.map((count) => (
            <button key={count} type="button" className="btn" aria-label={`${name} +${count}`} disabled={sheet.free === 0} onClick={click(() => onRaise(id, count))}>
              +{count}
            </button>
          ))}
          <button type="button" className="btn" aria-label={`${name} −1`} disabled={points === 0} onClick={click(() => onLower(id))}>
            −1
          </button>
        </li>
      ))}
    </ul>
    <button type="button" className="btn" disabled={sheet.attributes.every(({ points }) => points === 0)} onClick={click(onReset)}>Take back all points</button>
    <button type="button" className="btn" onClick={click(onClose)}>Close</button>
  </dialog>
);

export default HeroWindow;
