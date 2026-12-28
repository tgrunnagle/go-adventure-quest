import React, { useEffect, useRef } from 'react';
import './AdvancedOptionsDialog.css';

// The server refuses a longer room name (MaxRoomNameLength in backend/pkg/server/settings.go)
export const MAX_ROOM_NAME_LENGTH = 64;

// The optional features a room can turn off, by the names of the server's disabledFeatures,
// in the order the window lists them. matchOnly ones exist only in a game with rounds
export const OPTIONAL_FEATURES = [
  { name: 'awards', label: 'Awards', hint: 'Titles at the end of a match', matchOnly: true },
  { name: 'jump_pads', label: 'Jump pads', matchOnly: false },
  { name: 'spikes', label: 'Spikes', matchOnly: false },
  { name: 'crumbling_platforms', label: 'Crumbling platforms', matchOnly: false },
];

// The choices of the window as they are at first
export const DEFAULT_OPTIONS = {
  // Whether the player wants a new map every round. Free play has no rounds, so no rotation
  mapRotation: true,
  suddenDeath: false,
  // The names of the optional features that are off
  disabledFeatures: [],
};

// The optional features that are off and apply: in free play none of a match's. The line under
// the button counts them and the request sends them, so both read them here
const appliedDisabledFeatures = (options, isMatch) => options.disabledFeatures
  .filter(name => isMatch || !OPTIONAL_FEATURES.find(feature => feature.name === name)?.matchOnly);

// How many settings differ from their defaults, of those that apply
export function changedSettings(options, isMatch) {
  // Free play has no rounds, so neither of these applies in it
  const changed = ['mapRotation', 'suddenDeath']
    .filter(key => isMatch && options[key] !== DEFAULT_OPTIONS[key]).length;
  return changed + appliedDisabledFeatures(options, isMatch).length;
}

// What the line under the button to open the window says
export const settingsSummary = (options, isMatch) => {
  const changed = changedSettings(options, isMatch);
  if (changed === 0) return 'Default settings';
  return changed === 1 ? '1 setting changed' : `${changed} settings changed`;
};

// The settings of a request to create a game, from the choices. In free play no setting of a
// match is sent, and with every optional feature on there is no disabledFeatures
export function requestSettings(options, isMatch) {
  const disabledFeatures = appliedDisabledFeatures(options, isMatch).sort();
  return {
    mapRotation: isMatch && options.mapRotation,
    suddenDeath: isMatch && options.suddenDeath,
    ...(disabledFeatures.length > 0 && { disabledFeatures }),
  };
}

// A window over the page with the settings of a game other than its map and rounds: map
// rotation, sudden death and the optional features. It is open for as long as it is
// rendered. options are the choices of its draft, and onChange(patch) changes some of them; the
// page that shows it keeps the draft apart from the choices in effect. OK calls onOk, which
// applies the draft, and Cancel and Escape call onCancel, which drops it; okDisabled disables OK.
// Without onOk the window is read only, and has one Close button, which calls onCancel. isMatch
// says whether the game has rounds: without them the settings of a match are disabled, unticked
// and keep their choice for when rounds come back. The game page puts more fields above the
// settings (before), notes below them (children) and more buttons before OK (actions)
const AdvancedOptionsDialog = ({
  options, onChange, isMatch, disabled = false, onOk, okDisabled = false, okLabel = 'OK', onCancel,
  before, children, actions,
}) => {
  const dialogRef = useRef(null);
  const { disabledFeatures } = options;

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog.open) dialog.showModal();
  }, []);

  const toggleFeature = (name, on) => onChange({
    disabledFeatures: on ? disabledFeatures.filter(other => other !== name) : [...disabledFeatures, name],
  });

  return (
    <dialog ref={dialogRef} className="advanced-dialog" aria-labelledby="advanced-dialog-title" onClose={onCancel}>
      <div className="advanced-dialog-header">
        <h2 id="advanced-dialog-title">Advanced options</h2>
      </div>

      {before}

      <div className="form-group">
        <label className="checkbox-label">
          <input
            type="checkbox"
            checked={isMatch && options.mapRotation}
            onChange={(e) => onChange({ mapRotation: e.target.checked })}
            disabled={disabled || !isMatch}
          />
          New map every round
        </label>
      </div>

      <div className="form-group">
        <label className="checkbox-label">
          <input
            type="checkbox"
            checked={isMatch && options.suddenDeath}
            onChange={(e) => onChange({ suddenDeath: e.target.checked })}
            disabled={disabled || !isMatch}
            aria-describedby="sudden-death-hint"
          />
          Sudden death
        </label>
        <p id="sudden-death-hint" className="hint">Lava rises after 40 seconds</p>
      </div>

      <fieldset className="form-group advanced-features">
        <legend>Features</legend>
        {!isMatch && <p className="hint">Awards are part of a game with rounds</p>}
        {OPTIONAL_FEATURES.map(({ name, label, hint, matchOnly }) => {
          const offered = isMatch || !matchOnly;
          return (
            <div key={name} className="advanced-feature">
              <label className="checkbox-label">
                <input
                  type="checkbox"
                  checked={offered && !disabledFeatures.includes(name)}
                  onChange={(e) => toggleFeature(name, e.target.checked)}
                  disabled={disabled || !offered}
                  aria-describedby={hint ? `${name}-hint` : undefined}
                />
                {label}
              </label>
              {hint && <p id={`${name}-hint`} className="hint">{hint}</p>}
            </div>
          );
        })}
      </fieldset>

      {children}

      <div className="advanced-dialog-actions">
        {actions}
        {onOk ? (
          <>
            <button type="button" className="btn" onClick={onOk} disabled={okDisabled}>
              {okLabel}
            </button>
            <button type="button" className="btn" onClick={onCancel}>
              Cancel
            </button>
          </>
        ) : (
          <button type="button" className="btn" onClick={onCancel}>
            Close
          </button>
        )}
      </div>

    </dialog>
  );
};

export default AdvancedOptionsDialog;
