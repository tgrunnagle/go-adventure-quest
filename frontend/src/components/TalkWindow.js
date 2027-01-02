import { click } from '../click';
import './HeroWindows.css';
import './TalkWindow.css';

// What a hero got for its last choice, such as "You got: 150 experience, Longsword", or null for nothing
const gotText = (got) => got && `You got: ${[got.xp > 0 && `${got.xp} experience`, got.weapon].filter(Boolean).join(', ')}`;

// What an NPC says to the hero, and the choices of an answer. talk is as in GameModule.js, or null without a conversation:
// the region that reads each new line to a screen reader has to be there before the line
const TalkWindow = ({ talk, onChoose, onLeave }) => (
  <>
    <div className="talk-announcement" aria-live="polite">{talk && [`${talk.name}: ${talk.text}`, gotText(talk.got)].filter(Boolean).join(' ')}</div>
    {talk && (
      <dialog open className="game-window talk-window" aria-labelledby="talk-window-title">
        <h2 id="talk-window-title">{talk.name}</h2>
        <p>{talk.text}</p>
        {talk.got && <p className="talk-got">{gotText(talk.got)}</p>}
        <ol>
          {talk.choices.map(({ id, text }, i) => (
            <li key={id}>
              <button type="button" className="btn" aria-current={i === talk.selected || undefined} onClick={click(() => onChoose(i))}>
                <strong>{i + 1}</strong> {text}
              </button>
            </li>
          ))}
        </ol>
        <button type="button" className="btn" onClick={click(onLeave)}>Leave (Esc)</button>
      </dialog>
    )}
  </>
);

export default TalkWindow;
