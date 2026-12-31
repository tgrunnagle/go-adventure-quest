import React, { useEffect, useRef } from 'react';
import './ZoneMapWindow.css';

// The window of the zone map over the middle of the game. Like the inventory it is not modal, so that the player
// walks and fights on, and it can be seen through. The game draws the map on its canvas, which it also gives its
// size (drawZoneMap() in GameModule.js). unmarked are those without a mark on it: the players in other zones and the
// spectators, as { name, zone, isSpectator }
const ZoneMapWindow = ({ zoneName, unmarked, onClose }) => {
  const canvasRef = useRef(null);
  useEffect(() => {
    const canvas = canvasRef.current;
    window.gameInstance?.setZoneMapCanvas(canvas);
    return () => window.gameInstance?.setZoneMapCanvas(null);
  }, []);

  // A clicked button keeps the focus, and Space, a key of the game, would press it again
  const handleClose = (event) => {
    event.currentTarget.blur();
    onClose();
  };

  return (
    <dialog open className="zone-map-window" aria-label="Map">
      <canvas ref={canvasRef} role="img" aria-label={zoneName ? `Map of ${zoneName}` : 'Map of the zone'} />
      {unmarked.length > 0 && (
        <ul>
          {unmarked.map(({ name, zone, isSpectator }, i) => (
            // Two spectators may have one name
            <li key={i}>
              <strong>{name}</strong>: {zone}{isSpectator && ' (spectating)'}
            </li>
          ))}
        </ul>
      )}
      <button type="button" className="btn" onClick={handleClose}>Close</button>
    </dialog>
  );
};

export default ZoneMapWindow;
