// The clips of the actors that are drawn in poses: how many frames each has, from how many directions, and which frame
// shows when. The page picks frames by it, and scripts/poses.js has the poses that fill them

// The share of the recovery in which a blade crosses its arc
export const SWEEP_SHARE = 0.3;

// For each part of an attack or a roll (see Animation.js), at which progress each of its frames begins
const even = (count) => Array.from({ length: count }, (_, i) => i / count);
// A blade crosses its arc in the first share of the recovery, in so many of its frames. The others bring it back
const sweep = (crossing, count) => [
    ...even(crossing).map(at => at * SWEEP_SHARE), ...even(count - crossing).map(at => SWEEP_SHARE + at * (1 - SWEEP_SHARE)),
];

// How many frames a blade needs to cross its arc, and to go all the way round
export const CROSSING_FRAMES = 3;
export const WHIRL_CROSSING_FRAMES = 5;

// The frames of a clip are those of its parts, one part after the other, or count of them that go round.
// The directions are as far apart as each other on the ground, from the east on clockwise
export const CLIPS = {
    stand: { directions: 8, count: 4 },
    walk: { directions: 8, count: 8 },
    // The same with both hands at the weapon
    standTwo: { directions: 8, count: 4 },
    walkTwo: { directions: 8, count: 8 },
    // Its first frame is also that of a hero that stands under its guard
    guard: { directions: 8, count: 8 },
    strike: { directions: 16, parts: { windup: even(4), recovery: sweep(CROSSING_FRAMES, 6) } },
    strikeTwo: { directions: 16, parts: { windup: even(4), recovery: sweep(CROSSING_FRAMES, 6) } },
    // The bow is fully drawn in the last frame of the wind-up
    shot: { directions: 16, parts: { windup: even(5), recovery: even(3) } },
    bash: { directions: 16, parts: { windup: even(4), recovery: sweep(CROSSING_FRAMES, 6) } },
    whirl: { directions: 8, parts: { windup: even(4), recovery: sweep(WHIRL_CROSSING_FRAMES, 6) } },
    // A spell that goes ahead, and what goes out to all sides: a taunt, a nova and a chain
    cast: { directions: 8, parts: { windup: even(4), recovery: even(4) } },
    raise: { directions: 8, parts: { windup: even(4), recovery: even(4) } },
    roll: { directions: 8, parts: { roll: even(8) } },
    crouch: { directions: 8, parts: { recover: even(2) } },
    stagger: { directions: 8, count: 4 },
};

export const frameCount = ({ count, parts }) => count ?? Object.values(parts).reduce((sum, starts) => sum + starts.length, 0);

// Which of the directions of a clip is the nearest to one on the ground, in radians
export function directionOf({ directions }, dir) {
    const nearest = Math.round(dir * directions / (2 * Math.PI)) % directions;
    return (nearest + directions) % directions;
}

// The frame of a clip that shows at a progress of a part
export function frameOfPart({ parts }, part, progress) {
    let first = 0;
    for (const [name, starts] of Object.entries(parts)) {
        if (name === part) return first + Math.max(0, starts.findLastIndex(start => progress >= start));
        first += starts.length;
    }
    return 0;
}
