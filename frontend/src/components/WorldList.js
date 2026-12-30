import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { failureText, joinWorld } from '../play';
import { useLogin } from '../login';
import { forgetWorld, useWorlds } from '../worlds';

// The worlds of this browser in the lobby, or nothing without any. maps gives the names of their maps. isLoading and
// setIsLoading are shared with the lobby's forms, as only one game can be opened at a time
const WorldList = ({ maps, isLoading, setIsLoading }) => {
  const navigate = useNavigate();
  const worlds = useWorlds();
  const { account } = useLogin();
  // The code of the world that is being opened, or null
  const [openingCode, setOpeningCode] = useState(null);
  // Why a world could not be opened, by its code
  const [errors, setErrors] = useState({});

  const handlePlay = async ({ code, password, playerName }) => {
    setIsLoading(true);
    setOpeningCode(code);
    setErrors(errors => ({ ...errors, [code]: undefined }));
    try {
      navigate(await joinWorld({ playerName, code, password }));
    } catch (error) {
      console.error('Error opening a world:', error);
      setErrors(errors => ({ ...errors, [code]: failureText(error) }));
      setOpeningCode(null);
      setIsLoading(false);
    }
  };

  const mapName = (mapType) => maps.find(({ type }) => type === mapType)?.name ?? mapType;

  if (worlds.length === 0) return null;

  return (
    <section className="option-card worlds-card" aria-labelledby="worlds-title">
      <h2 id="worlds-title">Your Worlds</h2>
      <p>The worlds you have played in this browser. Remove only takes a world off this list</p>
      <ul className="worlds">
        {worlds.map((world) => (
          <li key={world.code}>
            <div className="world">
              <div className="world-text">
                <strong>{world.name}</strong>
                <span>{mapName(world.mapType)}, as {account?.name ?? world.playerName}</span>
              </div>
              <button type="button" className="btn" disabled={isLoading} aria-label={`Play ${world.name}`}
                onClick={() => handlePlay(world)}>
                {openingCode === world.code ? 'Opening...' : 'Play'}
              </button>
              <button type="button" className="btn" disabled={isLoading} aria-label={`Remove ${world.name}`}
                onClick={() => forgetWorld(world.code)}>
                Remove
              </button>
            </div>
            {errors[world.code] && <div className="error">{errors[world.code]}</div>}
          </li>
        ))}
      </ul>
    </section>
  );
};

export default WorldList;
