import React from 'react';
import { click } from '../click';
import './HeroWindows.css';

// A window over the game with the fires to which the player's hero can travel. It is not modal, so that the player can walk
// away while it is open. travel is { here, fires, isHunted } (see readTravel in Travel.js), and maps are those of the
// server in the order of the zones, with the names of their fires, or null before they are known
const TravelWindow = ({ travel, maps, onTravel, onClose }) => (
  <dialog open className="game-window travel-window" aria-labelledby="travel-title">
    <h2 id="travel-title">Travel</h2>
    {travel.isHunted && <p role="status">An enemy is after you</p>}
    {!maps && <p>Loading the fires…</p>}
    {maps?.map(({ type, name, fires }) => {
      const touched = (fires ?? []).filter(({ id }) => travel.fires.includes(id));
      return touched.length > 0 && (
        <section key={type} aria-label={name}>
          <h3>{name}</h3>
          <ul>
            {touched.map((fire) => (
              <li key={fire.id} className={fire.id === travel.here ? 'here' : undefined}>
                <span><strong>{fire.name}</strong></span>
                {fire.id === travel.here ? (
                  <em>You are here</em>
                ) : (
                  <button
                    type="button"
                    className="btn"
                    aria-label={`Travel to ${fire.name}`}
                    disabled={travel.isHunted}
                    onClick={click(() => onTravel(fire.id))}
                  >
                    Travel
                  </button>
                )}
              </li>
            ))}
          </ul>
        </section>
      );
    })}
    <button type="button" className="btn" onClick={click(onClose)}>Close (T)</button>
  </dialog>
);

export default TravelWindow;
