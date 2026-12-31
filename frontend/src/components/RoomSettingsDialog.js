import React, { useEffect, useRef, useState } from 'react';
import { changeSettings } from '../Api';
import { LoginError } from '../login';
import './RoomSettingsDialog.css';

// The server refuses a longer room name (MaxRoomNameLength in backend/pkg/engine/server/settings.go)
export const MAX_ROOM_NAME_LENGTH = 64;

const FAILED = 'The settings could not be saved';

// A window over the game page with the sound of this page, which everyone turns on and off for themselves
// at once, and the room's name: everyone sees it, and the game master changes it. In a training room, whose
// settings are null, there is the sound alone. The window is open for as long as it is rendered, and shows the name the room has until the game
// master types another. OK sends that one and closes the window once the server accepts it; a
// refusal keeps the window open with the reason and the typed name. Cancel and Escape drop it.
// Anyone but the game master has a Close button instead. Once the login has ended it closes, and onLoginEnded
// gets the reason
const RoomSettingsDialog = ({ roomId, playerToken, settings, isGameMaster, onClose, onLoginEnded }) => {
  const dialogRef = useRef(null);
  // The name the game master has typed and not sent, null while there is none
  const [draft, setDraft] = useState(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [hasSound, setHasSound] = useState(() => !window.gameInstance?.isMuted());
  const roomName = draft ?? settings?.roomName ?? '';
  const canRename = Boolean(settings) && isGameMaster;
  // A name of spaces only is no name, as the server says
  const nameMissing = !roomName.trim();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog.open) dialog.showModal();
  }, []);

  const switchSound = (event) => {
    setHasSound(event.target.checked);
    window.gameInstance?.setMuted(!event.target.checked);
  };

  const ok = async () => {
    if (roomName === settings.roomName) {
      onClose();
      return;
    }
    setSaving(true);
    setError('');
    try {
      const response = await changeSettings(roomId, playerToken, { roomName });
      if (response.success) {
        onClose();
        return;
      }
      setError(response.error || FAILED);
    } catch (failure) {
      if (failure instanceof LoginError && !failure.isTemporary) {
        onClose();
        onLoginEnded(failure.message);
        return;
      }
      const reason = failure instanceof LoginError ? failure.message : failure.response?.data?.error;
      setError(typeof reason === 'string' && reason ? reason : FAILED);
    }
    setSaving(false);
  };

  return (
    <dialog ref={dialogRef} className="settings-dialog" aria-labelledby="settings-dialog-title" onClose={onClose}>
      <h2 id="settings-dialog-title">World settings</h2>

      <label className="settings-switch">
        <input type="checkbox" role="switch" checked={hasSound} onChange={switchSound} />
        Sound
      </label>

      {settings && (
        <div className="form-group">
          <label htmlFor="room-name-input">World Name</label>
          <input
            id="room-name-input"
            type="text"
            value={roomName}
            onChange={(e) => {
              setDraft(e.target.value);
              setError('');
            }}
            maxLength={MAX_ROOM_NAME_LENGTH}
            disabled={!isGameMaster || saving}
            aria-describedby={nameMissing ? 'room-name-hint' : undefined}
          />
          {nameMissing && <p id="room-name-hint" className="hint">The world needs a name</p>}
        </div>
      )}

      {settings && !isGameMaster && <p className="hint">Only the game master can change the name</p>}
      {error && <p className="error">{error}</p>}

      <div className="settings-dialog-actions">
        {canRename ? (
          <>
            <button type="button" className="btn" onClick={ok} disabled={saving || nameMissing}>
              {saving ? 'Saving...' : 'OK'}
            </button>
            <button type="button" className="btn" onClick={onClose}>
              Cancel
            </button>
          </>
        ) : (
          <button type="button" className="btn" onClick={onClose}>
            Close
          </button>
        )}
      </div>
    </dialog>
  );
};

export default RoomSettingsDialog;
