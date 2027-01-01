import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { failureText, joinWorld } from '../play';
import { useLogin } from '../login';
import { forgetWorld, useWorlds } from '../worlds';

// The worlds of this browser in the menu of the lobby, or nothing without any: a button into the one played last, and the
// list of all. isLoading and setIsLoading are shared with the lobby's forms, as only one game can be opened at a time
const WorldList = ({ isLoading, setIsLoading }) => {
  const navigate = useNavigate();
  const worlds = useWorlds();
  const { account } = useLogin();
  // The button that opens a world now, by its ID, or null
  const [openingButton, setOpeningButton] = useState(null);
  // Why a world could not be opened, by the ID of the button
  const [errors, setErrors] = useState({});

  const handlePlay = async (button, { code, password, playerName }) => {
    setIsLoading(true);
    setOpeningButton(button);
    setErrors(errors => ({ ...errors, [button]: undefined }));
    try {
      navigate(await joinWorld({ playerName, code, password }));
    } catch (error) {
      console.error('Error opening a world:', error);
      setErrors(errors => ({ ...errors, [button]: failureText(error) }));
      setOpeningButton(null);
      setIsLoading(false);
    }
  };

  if (worlds.length === 0) return null;

  const [last] = worlds;
  const continueButton = `continue ${last.code}`;

  return (
    <>
      <button type="button" className="btn main-button" disabled={isLoading} onClick={() => handlePlay(continueButton, last)}>
        {openingButton === continueButton ? 'Opening...' : 'Continue'}
        {' '}
        <span className="world-name">{last.name}</span>
      </button>
      {errors[continueButton] && <div className="error">{errors[continueButton]}</div>}

      <section className="option-card worlds-card" aria-labelledby="worlds-title">
        <h2 id="worlds-title">Your Worlds</h2>
        <p>The worlds you have played in this browser. Remove only takes a world off this list</p>
        <ul className="worlds">
          {worlds.map((world) => {
            const playButton = `play ${world.code}`;
            return (
              <li key={world.code}>
                <div className="world">
                  <div className="world-text">
                    <strong>{world.name}</strong>
                    <span>As {account?.name ?? world.playerName}</span>
                  </div>
                  <button type="button" className="btn secondary" disabled={isLoading} aria-label={`Play ${world.name}`}
                    onClick={() => handlePlay(playButton, world)}>
                    {openingButton === playButton ? 'Opening...' : 'Play'}
                  </button>
                  <button type="button" className="btn secondary" disabled={isLoading} aria-label={`Remove ${world.name}`}
                    onClick={() => forgetWorld(world.code)}>
                    Remove
                  </button>
                </div>
                {errors[playButton] && <div className="error">{errors[playButton]}</div>}
              </li>
            );
          })}
        </ul>
      </section>
    </>
  );
};

export default WorldList;
