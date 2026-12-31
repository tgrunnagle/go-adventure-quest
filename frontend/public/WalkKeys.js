// The keys that walk, by the names that the server has for them, with the way on the screen that a player means by each,
// to the right and down
const ON_SCREEN = new Map([['W', [0, -1]], ['A', [-1, 0]], ['S', [0, 1]], ['D', [1, 0]]]);

export const isWalkKey = (key) => ON_SCREEN.has(key);

// The keys that the server has to hold so that a hero walks on the screen where the held keys say. For the server D goes
// to the east, which is down to the right on the screen, and S to the south, down to the left. So a key alone goes along
// both axes of the world, and two together along one. keys are in the order in which they were pressed: of two opposite
// ones the last counts
export function turnWalkKeys(keys) {
    let [right, down] = [0, 0];
    keys.filter(isWalkKey).map(key => ON_SCREEN.get(key)).forEach(([x, y]) => {
        if (x) right = x;
        if (y) down = y;
    });
    const [east, south] = [right + down, down - right];
    return [...(east ? [east > 0 ? 'D' : 'A'] : []), ...(south ? [south > 0 ? 'S' : 'W'] : [])];
}
