// Steers a hero from inside its page, as quest.js asks. A test that steers it with a call to the page for each step does that
// too late on a busy machine: the hero runs past the place, back and past it again. So the page itself looks every 10 ms and
// presses the keys and the mouse, and the test only waits for the end

// The page shows the ground turned: its axes lead down to the right (x) and down to the left (y). These are the keys that
// walk along them, by the signs of the way in x and y
export const KEYS_TO = {
  '0,0': '', '1,0': 'sd', '-1,0': 'wa', '0,1': 'sa', '0,-1': 'wd', '1,1': 's', '-1,-1': 'w', '1,-1': 'd', '-1,1': 'a',
};

// Runs in the page, and sees nothing of this file
function installPilot(KEYS_TO) {
  if (window.pilot) return;
  const LOOK_MS = 10;
  // Where the page shows the middle of the body of who stands on a place
  const BODY_HEIGHT_PX = 18;
  const STRIKE_EVERY_MS = 100;

  const states = () => Object.values(window.gameInstance?.gameStateManager.gameObjects ?? {}).map(({ serverState }) => serverState);
  const heroOf = (name) => states().find(({ objectType, name: its }) => objectType === 'hero' && its === name);
  const keysTo = (signX, signY) => KEYS_TO[`${signX},${signY}`];
  const signBeyond = (off, px) => (Math.abs(off) > px ? Math.sign(off) : 0);

  let held = '';
  // Holds these walking keys, and no other
  const hold = (keys) => {
    const before = held;
    held = keys;
    for (const key of before) if (!keys.includes(key)) window.dispatchEvent(new KeyboardEvent('keyup', { key }));
    for (const key of keys) if (!before.includes(key)) window.dispatchEvent(new KeyboardEvent('keydown', { key }));
  };

  // Calls step(hero) until it returns true, and lets the keys go then. Else the error says what the hero did not do
  const until = (name, whatFor, timeoutMs, step) => new Promise((resolve, reject) => {
    const deadline = Date.now() + timeoutMs;
    const look = () => {
      const hero = heroOf(name);
      let error = null;
      let isDone = false;
      try {
        isDone = step(hero);
      } catch (e) {
        error = e;
      }
      if (!isDone && !error && Date.now() > deadline) error = new Error(`${name} did not get ${whatFor}, but to ${hero?.x}, ${hero?.y}`);
      if (!isDone && !error) {
        setTimeout(look, LOOK_MS);
        return;
      }
      hold('');
      if (error) reject(error);
      else resolve();
    };
    look();
  });

  // Walks along one axis until the hero has passed a place on it, and lets the keys go without a stop
  const pass = (name, axis, place, { timeoutMs }) => {
    const way = Math.sign(place - heroOf(name)[axis]);
    return until(name, `to ${axis} ${place}`, timeoutMs, (hero) => {
      if (hero && (place - hero[axis]) * way <= 0) return true;
      hold(axis === 'x' ? keysTo(way, 0) : keysTo(0, way));
      return false;
    });
  };

  // Runs from place to place without a stop, within withinPx on each axis
  const run = (name, places, { withinPx, timeoutMs }) => {
    let left = places;
    return until(name, `along ${JSON.stringify(places)}`, timeoutMs, (hero) => {
      if (!hero) return false;
      const { x, y, dead } = hero;
      const isAt = (place) => Math.abs(place.x - x) <= withinPx && Math.abs(place.y - y) <= withinPx;
      while (left.length > 0 && isAt(left[0])) left = left.slice(1);
      if (left.length === 0) return true;
      if (dead) throw new Error(`${name} died at ${x}, ${y}`);
      hold(keysTo(signBeyond(left[0].x - x, 10), signBeyond(left[0].y - y, 10)));
      return false;
    });
  };

  // From now on waits until another hero loses health, runs from place to place then, and presses a key as soon as it is
  // there. It returns at once, and endHelp() waits for the end
  let helping = null;
  const help = async (name, hurtName, places, key, { withinPx, timeoutMs }) => {
    const { h } = heroOf(hurtName);
    await until(name, `to see ${hurtName} hurt`, timeoutMs, () => heroOf(hurtName)?.h < h);
    await run(name, places, { withinPx, timeoutMs });
    for (const type of ['keydown', 'keyup']) window.dispatchEvent(new KeyboardEvent(type, { key }));
  };
  const startHelp = (...args) => {
    helping = help(...args);
    helping.catch(() => {}); // endHelp() throws it
  };
  const endHelp = () => helping;

  // Walks to a place and stands there, within withinPx on each axis. It lets the keys of an axis go near the middle and sets
  // out again only once the server has all of its keys and the hero stands, so it never turns back for a place that is old.
  // With oneByOne it walks along x first and then along y
  const stop = (name, place, { withinPx, oneByOne, timeoutMs }) => {
    const axes = ['x', 'y'];
    const way = { x: 0, y: 0 };
    return until(name, `to stand at ${JSON.stringify(place)}`, timeoutMs, (hero) => {
      if (!hero) return false;
      const off = (axis) => place[axis] - hero[axis];
      for (const axis of axes) if (off(axis) * way[axis] <= withinPx / 3) way[axis] = 0;
      if (!held) {
        const { pending } = window.gameInstance.gameStateManager.prediction;
        if (pending.length > 0 || hero.dx !== 0 || hero.dy !== 0) return false;
        const far = axes.filter(axis => Math.abs(off(axis)) > withinPx);
        if (far.length === 0) return true;
        for (const axis of oneByOne ? far.slice(0, 1) : far) way[axis] = Math.sign(off(axis));
      }
      hold(keysTo(way.x, way.y));
      return false;
    });
  };

  // Holds keys until the hero is in another room than now
  const leave = (name, keys, { timeoutMs }) => {
    const { roomId } = window.gameInstance.roomInfo;
    return until(name, 'through the passage', timeoutMs, (hero) => {
      if (hero && window.gameInstance.roomInfo.roomId !== roomId) return true;
      hold(keys);
      return false;
    });
  };

  // Where the page shows a place on the ground of the map, or what is some px above it
  const onPage = (place, heightPx) => {
    const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
    const { x, y } = gameStateManager.camera.toCanvas(place);
    const rect = canvas.getBoundingClientRect();
    return {
      x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      y: rect.top + canvas.clientTop + (y - heightPx) * canvas.clientHeight / canvasSizeY,
    };
  };

  const click = ({ x: clientX, y: clientY }) => {
    for (const type of ['mousemove', 'mousedown', 'mouseup']) {
      window.gameInstance.canvas.dispatchEvent(new MouseEvent(type, { button: 0, clientX, clientY, bubbles: true }));
    }
  };

  // Goes after the nearest living enemy, or the one with an ID, and strikes it in reach, until stopFight(). A hero that dies
  // goes on once it is back. With a way, it first walks along that, until the enemy sees it
  let fight = null;
  const startFight = (name, { id, way, strikeFromPx }) => {
    const mine = {};
    fight = mine;
    let left = way;
    let struckAtMs = -Infinity;
    const step = () => {
      const hero = heroOf(name);
      const away = ({ x, y }) => Math.hypot(x - hero.x, y - hero.y);
      if (!hero || hero.dead) {
        left = way;
        hold('');
        return;
      }
      const [enemy] = states().filter(state => state.objectType === 'enemy' && !state.dead && (!id || state.id === id))
        .sort((a, b) => away(a) - away(b));
      if (!enemy) {
        hold('');
        return;
      }
      if (way.length > 0 && !enemy.eng) {
        if (left.length > 1 && away(left[0]) < 20) left = left.slice(1);
        hold(keysTo(signBeyond(left[0].x - hero.x, 10), signBeyond(left[0].y - hero.y, 10)));
        return;
      }
      left = way;
      if (away(enemy) >= strikeFromPx + enemy.rad) {
        hold(keysTo(signBeyond(enemy.x - hero.x, 10), signBeyond(enemy.y - hero.y, 10)));
        return;
      }
      hold('');
      if (hero.sw || hero.act || performance.now() - struckAtMs < STRIKE_EVERY_MS) return;
      struckAtMs = performance.now();
      click(onPage(enemy, BODY_HEIGHT_PX));
    };
    const look = () => {
      if (fight !== mine) return;
      step();
      setTimeout(look, LOOK_MS);
    };
    look();
  };
  const stopFight = () => {
    fight = null;
    hold('');
  };

  window.pilot = { hold, pass, run, startHelp, endHelp, stop, leave, onPage, startFight, stopFight };
}

const piloted = new WeakSet();

// Calls a function of the pilot in the page, and waits for its end
export async function pilot(page, task, ...args) {
  if (!piloted.has(page)) {
    piloted.add(page);
    // For this document and those that the page loads later
    await page.addInitScript(installPilot, KEYS_TO);
    await page.evaluate(installPilot, KEYS_TO);
  }
  return page.evaluate(([task, args]) => window.pilot[task](...args), [task, args]);
}
