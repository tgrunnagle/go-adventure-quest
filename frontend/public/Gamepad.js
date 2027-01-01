import { Constants } from './Constants.js';

// Phases of a control. It starts as WAITING, which counts as released but has to be
// released before it can be pressed: so one that is held when the reading starts does nothing.
const WAITING = 'waiting';
const UP = 'up';
const DOWN = 'down';

const axis = (pad, index) => pad.axes[index] ?? 0;

// Both sticks are positive to the right and downwards on the screen
const stick = (level, pressAt, releaseBelow, does) => ({ level, pressAt, releaseBelow, ...does });
const button = (index, does) => ({
    isButton: true, level: (pad) => Number(pad.buttons[index]?.pressed ?? false), pressAt: 1, releaseBelow: 1, ...does,
});
const trigger = (index, does) => ({
    isButton: true,
    level: (pad) => pad.buttons[index]?.value ?? 0,
    pressAt: Constants.PAD_TRIGGER_PRESS,
    releaseBelow: Constants.PAD_TRIGGER_RELEASE,
    ...does,
});

// The controls of an Xbox controller, by their indices in the standard mapping
// (https://w3c.github.io/gamepad/#remapping), and what each one does
const CONTROLS = [
    stick((pad) => -axis(pad, 0), Constants.PAD_WALK_PRESS, Constants.PAD_WALK_RELEASE, { key: 'A' }),
    stick((pad) => axis(pad, 0), Constants.PAD_WALK_PRESS, Constants.PAD_WALK_RELEASE, { key: 'D' }),
    stick((pad) => -axis(pad, 1), Constants.PAD_VERTICAL_PRESS, Constants.PAD_VERTICAL_RELEASE, { key: 'W' }),
    stick((pad) => axis(pad, 1), Constants.PAD_VERTICAL_PRESS, Constants.PAD_VERTICAL_RELEASE, { key: 'S' }),
    stick((pad) => Math.hypot(axis(pad, 2), axis(pad, 3)), Constants.PAD_AIM_PRESS, Constants.PAD_AIM_PRESS, { aims: true }),
    button(0, { slot: 1, picksChoice: true }), // A
    button(1, { dodges: true }), // B
    button(2, { key: 'SPACE' }), // X
    button(3, { interacts: true }), // Y
    button(4, { slot: 2 }), // LB
    button(5, { switchesWeapon: true }), // RB
    trigger(6, { guards: true }), // LT
    trigger(7, { attacks: true }), // RT
    button(8), // View
    button(9), // Menu
    button(10, { slot: 3 }), // left stick, pressed
    button(11, { slot: 4 }), // right stick, pressed
    button(12, { key: 'W', isDPad: true, step: -1 }), // D-pad up
    button(13, { key: 'S', isDPad: true, step: 1 }), // D-pad down
    button(14, { key: 'A', isDPad: true }), // D-pad left
    button(15, { key: 'D', isDPad: true }), // D-pad right
    button(16), // Xbox button
];

// The order in which keys pressed at once are sent, so that an attack goes last
const KEY_ORDER = ['A', 'D', 'S', 'W', 'SPACE'];

// The first connected controller with the standard mapping, or null. Browsers report
// none before a button on it is pressed, and reading them can be forbidden.
export function findPad() {
    try {
        const pads = Array.from(navigator.getGamepads?.() ?? []);
        return pads.find(pad => pad?.connected && pad.mapping === 'standard') ?? null;
    } catch {
        return null;
    }
}

const nextPhase = ({ pressAt, releaseBelow }, level, phase) => {
    if (level < releaseBelow) return UP;
    return phase === UP && level >= pressAt ? DOWN : phase;
};

// What a controller does now. previous is the result for the last frame, or null when
// the reading starts. In a conversation, as isTalking says, the D-pad moves between the choices and A picks one. As that
// begins or ends, a held D-pad has to be let go of first
export function readPad(pad, previous = null, isTalking = false) {
    const phases = CONTROLS.map((control, i) => {
        const isNew = !previous || (control.isDPad && previous.isTalking !== isTalking);
        return nextPhase(control, control.level(pad), isNew ? WAITING : previous.phases[i]);
    });
    const held = CONTROLS.filter((_, i) => phases[i] === DOWN);
    const pressed = CONTROLS.filter((_, i) => phases[i] === DOWN && previous?.phases[i] !== DOWN);

    return {
        index: pad.index,
        phases,
        isTalking,
        // The keys held: the ways on the screen to walk, and SPACE to attack
        keys: KEY_ORDER.filter(key => held.some(control => control.key === key && !(isTalking && control.isDPad))),
        // The angle of the right stick on the screen in radians, 0 to the right and positive down, or
        // null while it is let go
        aimAngle: held.some(control => control.aims) ? Math.atan2(axis(pad, 3), axis(pad, 2)) : null,
        // Whether the guard is held
        isGuardHeld: held.some(control => control.guards),
        // Pressed since the last frame
        isAttackPressed: pressed.some(control => control.attacks),
        // The slots of the hero whose active skills it uses, from 1 on
        slotsPressed: pressed.filter(control => control.slot !== undefined && !(isTalking && control.picksChoice)).map(control => control.slot),
        // In a conversation: how many choices further down it goes, and whether it picks the one that it is at
        choiceStep: isTalking ? pressed.reduce((sum, { step = 0 }) => sum + step, 0) : 0,
        isChoicePicked: isTalking && pressed.some(control => control.picksChoice),
        isDodgePressed: pressed.some(control => control.dodges),
        isInteractPressed: pressed.some(control => control.interacts),
        isNextWeaponPressed: pressed.some(control => control.switchesWeapon),
        isButtonPressed: pressed.some(control => control.isButton),
    };
}
