import React from 'react';
import { click } from '../click';
import './HeroWindows.css';

const RAISES = [1, 5];

const pointsText = (count) => `${count} free ${count === 1 ? 'point' : 'points'}`;

const Attribute = ({ attribute: { id, name, value, gives, canLower, heldBy }, free, onRaise, onLower }) => (
  <li>
    <span>
      <strong>{name} {value}</strong>
      {gives !== null && <small>{gives}</small>}
      {heldBy && <small className="needs">{heldBy}</small>}
    </span>
    {RAISES.map((count) => (
      <button key={count} type="button" className="btn" aria-label={`${name} +${count}`} disabled={free === 0} onClick={click(() => onRaise(id, count))}>
        +{count}
      </button>
    ))}
    <button type="button" className="btn" aria-label={`${name} −1`} disabled={!canLower} onClick={click(() => onLower(id))}>
      −1
    </button>
  </li>
);

// For each slot a button that puts the skill there, or empties the slot that it is in
const Slots = ({ id, name, slots, onAssign }) => (
  <span className="slots" role="group" aria-label={`Slot of ${name}`}>
    Slot
    {slots.map((isHere, i) => (
      <button key={i} type="button" className="btn" aria-label={`${name} in slot ${i + 1}`} aria-pressed={isHere} onClick={click(() => onAssign(isHere ? null : id, i + 1))}>
        {i + 1}
      </button>
    ))}
  </span>
);

const Skill = ({ skill: { id, name, rank, lastRank, now, next, details, needsWeapon, canLearn, missing, canUnlearn, heldBy, slots }, onLearn, onUnlearn, onAssign }) => (
  <li>
    <span>
      <strong>{name} {rank}{lastRank !== null && ` / ${lastRank}`}</strong>
      {now !== null && <small>{now}{next !== null && `, next ${next}`}</small>}
      {details !== null && <small>{details}</small>}
      {[needsWeapon, ...missing, heldBy].filter(Boolean).map((text) => <small key={text} className="needs">{text}</small>)}
    </span>
    <button type="button" className="btn" aria-label={`${name} +1`} disabled={!canLearn} onClick={click(() => onLearn(id))}>
      +1
    </button>
    <button type="button" className="btn" aria-label={`${name} −1`} disabled={!canUnlearn} onClick={click(() => onUnlearn(id))}>
      −1
    </button>
    {slots !== null && <Slots id={id} name={name} slots={slots} onAssign={onAssign} />}
  </li>
);

// A window over the game with the level, the attributes and the skill trees of the player's hero. It is not modal, as the
// inventory. sheet is that of heroSheet in Progression.js. onRaise gets the ID of an attribute and how many points to spend
// on it, at most, and onLower, onLearn and onUnlearn the ID of an attribute or a skill. onAssign gets the ID of an active skill,
// or null to empty the slot, and the number of a slot from 1 on
const HeroWindow = ({ sheet, onRaise, onLower, onReset, onLearn, onUnlearn, onAssign, onResetSkills, onClose }) => (
  <dialog open className="game-window hero-window" aria-labelledby="hero-title">
    <h2 id="hero-title">Hero</h2>
    <p>Level {sheet.level}</p>
    <section aria-label="Attributes">
      <h3>Attributes: {pointsText(sheet.free)}</h3>
      <ul>
        {sheet.attributes.map((attribute) => (
          <Attribute key={attribute.id} attribute={attribute} free={sheet.free} onRaise={onRaise} onLower={onLower} />
        ))}
      </ul>
      <button type="button" className="btn" disabled={!sheet.attributes.some(({ canLower }) => canLower)} onClick={click(onReset)}>Take back all points</button>
    </section>
    <section aria-label="Skills">
      <h3>Skills: {pointsText(sheet.freeSkills)}</h3>
      {sheet.trees.map(({ name, skills }) => (
        <React.Fragment key={name}>
          <h4>{name}</h4>
          <ul aria-label={name}>
            {skills.map((skill) => (
              <Skill key={skill.id} skill={skill} onLearn={onLearn} onUnlearn={onUnlearn} onAssign={onAssign} />
            ))}
          </ul>
        </React.Fragment>
      ))}
      <button type="button" className="btn" disabled={!sheet.trees.some(({ skills }) => skills.some(({ rank }) => rank > 0))} onClick={click(onResetSkills)}>Take back all points</button>
    </section>
    <button type="button" className="btn" onClick={click(onClose)}>Close</button>
  </dialog>
);

export default HeroWindow;
