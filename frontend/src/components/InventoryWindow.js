import React from 'react';
import { click } from '../click';
import './InventoryWindow.css';

// A window over the game with the weapons of the player's hero. It is not modal, so that the player
// can walk and attack while it is open. inventory is { weapons, canAct } (see Inventory.js): the first
// weapon is the sword, which every hero has and which cannot be dropped
const InventoryWindow = ({ inventory, onEquip, onDrop, onClose }) => (
  <dialog open className="inventory-window" aria-labelledby="inventory-title">
    <h2 id="inventory-title">Inventory</h2>
    <ul>
      {inventory.weapons.map(({ id, name, damage, attackSet, isEquipped }) => (
        <li key={id} className={isEquipped ? 'equipped' : undefined}>
          <span>
            <strong>{name}</strong>
            {damage !== null && <small>{damage} damage, {attackSet}</small>}
          </span>
          {isEquipped ? (
            <em>Equipped</em>
          ) : (
            <button type="button" className="btn" disabled={!inventory.canAct} onClick={click(() => onEquip(id))}>
              Equip
            </button>
          )}
          {id && (
            <button type="button" className="btn" disabled={!inventory.canAct} onClick={click(() => onDrop(id))}>
              Drop
            </button>
          )}
        </li>
      ))}
    </ul>
    <button type="button" className="btn" onClick={click(onClose)}>Close</button>
  </dialog>
);

export default InventoryWindow;
