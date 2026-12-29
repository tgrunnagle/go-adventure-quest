import React from 'react';

// What every game has
const CommonControls = () => (
  <>
    <p>Click <strong>Spectate</strong> to watch without playing, and <strong>Play</strong> to come back</p>
    <p>Press <strong>M</strong> to mute or unmute the sound</p>
    <p>With an Xbox controller:</p>
  </>
);

const ArcheryControls = () => (
  <>
    <p><strong>A</strong> and <strong>D</strong> to move, <strong>W</strong> to jump, <strong>S</strong> to fall fast</p>
    <p><strong>Space</strong> to dash towards the held keys, or along your aim with none held</p>
    <p><strong>W</strong> in the air beside a wall to kick off it, also after your last jump or dash, but not twice in a row on the same side</p>
    <p>Land on another player from above to kill it and bounce off</p>
    <p>Click, hold, and release left mouse button to shoot arrows</p>
    <p>Right click catches an arrow, or cancels a shot while drawing</p>
    <p>Don't forget to pick up grounded arrows if you run out: they vanish after 15 seconds</p>
    <CommonControls />
    <p><strong>Left stick</strong> or <strong>D-pad</strong> to move, up to jump, and down to fall fast</p>
    <p><strong>A</strong> also jumps, <strong>LB</strong> or <strong>X</strong> to dash</p>
    <p><strong>Right stick</strong> to aim, hold and release <strong>RT</strong> to shoot arrows</p>
    <p><strong>LT</strong> or <strong>B</strong> catches an arrow, or cancels a shot while drawing</p>
  </>
);

const QuestControls = () => (
  <>
    <p><strong>W</strong>, <strong>A</strong>, <strong>S</strong> and <strong>D</strong> to walk</p>
    <p>Left click or <strong>Space</strong> to strike where you point. You stand still while you strike</p>
    <p>Step out of the way when an enemy raises its club</p>
    <p><strong>E</strong> to pick up a weapon, <strong>Q</strong> for your next weapon, <strong>I</strong> to open or close your inventory, where you can also drop one</p>
    <p>Touch a fire to come back there after you die</p>
    <CommonControls />
    <p><strong>Left stick</strong> or <strong>D-pad</strong> to walk</p>
    <p><strong>Right stick</strong> to aim, <strong>RT</strong>, <strong>LB</strong> or <strong>X</strong> to strike</p>
    <p><strong>Y</strong> to pick up a weapon, <strong>RB</strong> for your next weapon</p>
  </>
);

const CONTROLS = { archery: ArcheryControls, quest: QuestControls };

// The controls of a game, by its name on the server
const GameControls = ({ game }) => {
  const Controls = CONTROLS[game] ?? CommonControls;
  return <Controls />;
};

export default GameControls;
