import {
  closeRoomSettings, createGame, expect, expectRolls, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import {
  aimBy, enemyOf, headFor, letGo, onPage, runToShieldbearer, SHIELDBEARER, strike, STRIKE_FROM_PX, strikeInReach, walkTo,
} from './quest.js';

// Outside the gate of the camp, which is open from y = 160 to 240, and the enemy that stands there
const OUTSIDE = { x: 480, y: 280 };
const ENEMY = 'enemy-30-9';
// Against the outer side of the camp's wall below the gate, whose edge is at x = 420. The enemy sees a hero there
const AT_WALL = { x: 434, y: 280 };

// Notes in the page, from now on, the stamina of its hero each time that it changes, or 100 ms later, with how full
// the bar shows it, from 0 to 1, and whether the bar flashes. Returns a function that reads the notes
async function noteStamina(page) {
  await page.evaluate(() => {
    window.staminaNotes = [];
    const BAR = [232, 195, 60]; // HERO_STAMINA_COLOR in Constants.js
    const FLASH = [255, 106, 92]; // HUD_STAMINA_FLASH_COLOR
    // The row through the middle of the bar, below that of the health, in game pixels
    const [left, width, y] = [20, 190, 528];
    let [lastSt, lastMs] = [null, 0];
    const look = () => {
      const { ctx, gameStateManager: { gameObjects, currentPlayerObjectId } } = window.gameInstance;
      const hero = gameObjects[currentPlayerObjectId]?.serverState;
      // To read the canvas in each frame would slow the page down
      if (hero && (hero.st !== lastSt || performance.now() - lastMs > 100)) {
        [lastSt, lastMs] = [hero.st, performance.now()];
        const from = ctx.getTransform().transformPoint({ x: left, y });
        const to = ctx.getTransform().transformPoint({ x: left + width, y });
        const { data } = ctx.getImageData(from.x, from.y, to.x - from.x, 1);
        const share = (color) => {
          let count = 0;
          for (let i = 0; i < data.length; i += 4) count += Number(color.every((value, j) => data[i + j] === value));
          return count / (data.length / 4);
        };
        window.staminaNotes.push({ st: hero.st, mst: hero.mst, bar: share(BAR), isFlashing: share(FLASH) > 0.5 });
      }
      requestAnimationFrame(look);
    };
    // After the game's own callback, so that the bar is that of the state
    requestAnimationFrame(look);
  });
  return () => page.evaluate(() => window.staminaNotes);
}

test('AC1.4: a player strikes until its stamina is gone, and sees the bar fall, flash and fill again', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  const notes = await noteStamina(alice);
  const stamina = async () => (await heroOf(alice, 'Alice')).st;
  expect(await stamina()).toBe(100);

  await expect.poll(async () => {
    await alice.locator('canvas').click();
    return stamina();
  }, { intervals: [100], timeout: 15_000 }).toBe(0);
  // One more, which finds none
  await alice.locator('canvas').click();
  await expect.poll(async () => (await notes()).some(({ st, isFlashing }) => st === 0 && isFlashing)).toBe(true);
  await expect.poll(stamina, { timeout: 10_000 }).toBe(100);
  await expect.poll(async () => (await notes()).at(-1)).toMatchObject({ st: 100, isFlashing: false });

  const seen = await notes();
  for (const { st, mst, bar } of seen) {
    expect(mst).toBe(100);
    expect(Math.abs(bar - st / mst), `a bar of ${bar} for ${st}`).toBeLessThan(0.02);
  }
  // Blow by blow down to nothing, and then up again by itself
  const values = seen.map(({ st }) => st);
  expect(values).toEqual(expect.arrayContaining([100, 85, 70, 0]));
  const refill = values.slice(values.lastIndexOf(0));
  expect(refill).toEqual([...refill].sort((a, b) => a - b));
  expect(new Set(refill).size).toBeGreaterThan(5);
});

// Notes in the page, each frame from now on, each blow of the enemy: whether the hero was in a roll as it fell,
// its health before and after it, and its place. window.windupStartMs is when the wind-up that runs began, or null
async function noteBlows(page, id, name) {
  await page.evaluate(([id, name]) => {
    window.notedBlows = [];
    window.windupStartMs = null;
    let [last, before] = ['', null];
    const look = () => {
      const states = Object.values(window.gameInstance.gameStateManager.gameObjects).map(({ serverState }) => serverState);
      const swing = states.find(state => state.id === id)?.sw ?? '';
      const hero = states.find(state => state.name === name);
      if (swing === 'recovery' && last === 'windup') {
        window.notedBlows.push({ act: hero.act, before, h: hero.h, x: hero.x, y: hero.y });
      }
      if (swing !== last) window.windupStartMs = swing === 'windup' ? performance.now() : null;
      [last, before] = [swing, hero.h];
      requestAnimationFrame(look);
    };
    look();
  }, [id, name]);
  return () => page.evaluate(() => window.notedBlows);
}

test('AC2.1: with its back to a wall, a hero that rolls under the club takes no harm, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await walkTo(alice, 'Alice', 'x', OUTSIDE.x);
  for (const place of [OUTSIDE, AT_WALL]) {
    // Back again if she goes too far while the keys are let go
    await expect.poll(async () => {
      const hero = await heroOf(alice, 'Alice');
      await headFor(alice, hero, place);
      return hero.dx === 0 && hero.dy === 0 && Math.abs(hero.x - place.x) <= 10 && Math.abs(hero.y - place.y) <= 10;
    }, { intervals: [30] }).toBe(true);
  }
  await aimBy(alice, 'Alice', 100, 0);
  const [blows, bobsBlows] = [await noteBlows(alice, ENEMY, 'Alice'), await noteBlows(bob, ENEMY, 'Alice')];

  // Here the club reaches her while she stands. It may have done so before, on her way
  await expect.poll(async () => (await blows()).length, { timeout: 15_000 }).toBeGreaterThan(0);
  const [first] = await blows();
  expect(first.act).toBe('');
  expect(first.before - first.h).toBe(20);

  // She rolls while the club is up, against the wall, so she stays within its reach. A page that is slow presses
  // too late or too early, which costs her health: she has enough for three attempts
  let evaded;
  for (let attempt = 0; attempt < 3 && !evaded; attempt++) {
    // Not in a wind-up that runs already, which may be almost over
    await alice.waitForFunction(() => window.windupStartMs === null, null, { timeout: 15_000 });
    const seen = (await blows()).length;
    const { h } = await heroOf(alice, 'Alice');
    await alice.waitForFunction(() => window.windupStartMs !== null && performance.now() - window.windupStartMs > 200,
      null, { timeout: 15_000 });
    await alice.keyboard.press('Space');
    await expect.poll(async () => (await blows()).length).toBeGreaterThan(seen);
    const blow = (await blows())[seen];
    if (blow.act === 'roll' && blow.h === h) evaded = blow;
  }
  expect(evaded, JSON.stringify(await blows())).toBeDefined();
  expect(Math.hypot(evaded.x - first.x, evaded.y - first.y)).toBeLessThan(12);
  // Bob saw the same: the blow fell, she rolled, and her health stayed
  await expect.poll(async () => (await bobsBlows()).some(({ act, h }) => act === 'roll' && h === evaded.h)).toBe(true);
});

test('AC2.1: in open ground a roll moves the hero, on the page of the other player too', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  // In the camp, out of sight of every enemy, with a free way to the east
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  await walkTo(alice, 'Alice', 'x', 140);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dx).toBe(0);
  const start = await heroOf(bob, 'Alice');
  // Without a key held she rolls away from the mouse
  await aimBy(alice, 'Alice', -50, 0);
  await expectRolls(alice, 'Alice', () => alice.keyboard.press('Space'), bob);
  for (const page of [bob, alice]) {
    await expect.poll(async () => (await heroOf(page, 'Alice')).act).toBe('');
    const end = await heroOf(page, 'Alice');
    expect(end.x - start.x).toBeGreaterThan(100);
    expect(end.x - start.x).toBeLessThan(115);
    expect(Math.abs(end.y - start.y)).toBeLessThan(5);
  }
  expect((await heroOf(alice, 'Alice')).h).toBe(100);
});

test('AC2.7: Space rolls and does not strike, and in a text field it does neither', async ({ newPlayerPage }) => {
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await openRoomSettings(alice);
  // The click on the button of the page was a strike too
  await expect.poll(async () => (await heroOf(alice, 'Alice')).sw).toBe('');
  // What the hero has done, seen in each frame from here on
  await alice.evaluate(() => {
    window.done = new Set();
    const look = () => {
      const { gameObjects, currentPlayerObjectId } = window.gameInstance.gameStateManager;
      const { act, sw } = gameObjects[currentPlayerObjectId]?.serverState ?? {};
      [act, sw].filter(Boolean).forEach(part => window.done.add(part));
      requestAnimationFrame(look);
    };
    look();
  });
  const done = () => alice.evaluate(() => [...window.done].sort());

  const field = roomSettings(alice).getByRole('textbox').first();
  await field.fill('a');
  await field.press('Space');
  await field.press('b');
  await expect(field).toHaveValue('a b');
  // Long enough for a roll or an attack that should not begin
  await alice.waitForTimeout(400);
  expect(await done()).toEqual([]);
  await closeRoomSettings(alice, 'Cancel');

  await alice.keyboard.press('Space');
  await expect.poll(done).toEqual(['recover', 'roll']);
  await expect.poll(async () => (await heroOf(alice, 'Alice')).act).toBe('');
  expect(await done()).toEqual(['recover', 'roll']);
});

// Walks out of the camp to the place where the enemy comes, and stops there
async function goOutside(page, name) {
  await walkTo(page, name, 'x', OUTSIDE.x);
  await expect.poll(async () => {
    const hero = await heroOf(page, name);
    await headFor(page, hero, OUTSIDE);
    return hero.dx === 0 && hero.dy === 0 && Math.abs(hero.x - OUTSIDE.x) <= 10 && Math.abs(hero.y - OUTSIDE.y) <= 10;
  }, { intervals: [30] }).toBe(true);
}

// Points the mouse at the enemy, where the page shows it
async function aimAtEnemy(page, id = ENEMY) {
  const { x, y } = await enemyOf(page, id);
  const at = await onPage(page, { x, y });
  await page.mouse.move(at.x, at.y);
}

// Notes in the page, each frame from now on, each change of what matters of the hero and of the enemy, and each
// event of a guard. Returns a function that reads the notes. window.windupMs is for how long the wind-up of the
// enemy has run, or null
async function noteFight(page, name) {
  await page.evaluate(([id, name]) => {
    const { gameStateManager } = window.gameInstance;
    window.fight = { heroes: [], enemies: [], defended: [] };
    let [heroSeen, enemySeen, swing, startMs] = ['', '', '', null];
    window.windupMs = () => (startMs === null ? null : performance.now() - startMs);
    const handle = gameStateManager.handleActorDefended.bind(gameStateManager);
    gameStateManager.handleActorDefended = (data) => {
      const hero = gameStateManager.gameObjects[data.objectID]?.serverState;
      if (hero?.name === name) window.fight.defended.push({ how: data.how, attackerID: data.attackerID, h: hero.h, st: hero.st });
      handle(data);
    };
    const look = () => {
      const states = Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState);
      const hero = states.find(state => state.objectType === 'hero' && state.name === name);
      const enemy = states.find(state => state.id === id);
      if (hero) {
        const { act, h, st } = hero;
        if (JSON.stringify([act, h, st]) !== heroSeen) window.fight.heroes.push({ act, h, st });
        heroSeen = JSON.stringify([act, h, st]);
      }
      if (enemy) {
        const { act, h, x, y, sw } = enemy;
        if (JSON.stringify([act, h, x, y]) !== enemySeen) window.fight.enemies.push({ act, h, x, y });
        enemySeen = JSON.stringify([act, h, x, y]);
        if (sw !== swing) startMs = sw === 'windup' ? performance.now() : null;
        swing = sw;
      }
      requestAnimationFrame(look);
    };
    look();
  }, [ENEMY, name]);
  return () => page.evaluate(() => window.fight);
}

test('AC1.1: a guard towards a skeleton costs stamina and no health until it breaks, as both players see', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await walkTo(alice, 'Alice', 'x', 400);
  await aimBy(alice, 'Alice', 100, 0);
  const [fight, bobsFight] = [await noteFight(alice, 'Alice'), await noteFight(bob, 'Alice')];
  // Long before the first blow, so that it is not parried
  await alice.mouse.down({ button: 'right' });
  await expect.poll(async () => (await heroOf(bob, 'Alice')).act).toBe('guard');

  await expect.poll(async () => {
    await aimAtEnemy(alice);
    return (await fight()).defended.map(({ how }) => how);
  }, { intervals: [50], timeout: 30_000 }).toEqual(['block', 'block', 'block', 'break']);
  await alice.mouse.up({ button: 'right' });

  for (const read of [fight, bobsFight]) {
    await expect.poll(async () => (await read()).heroes.some(({ act }) => act === 'stagger')).toBe(true);
    const { defended, heroes } = await read();
    // Stamina comes back at once after the break, so a little of it may be there by the first update
    const broken = defended.at(-1);
    expect(broken.st).toBeLessThan(10);
    expect(defended).toEqual([
      { how: 'block', attackerID: ENEMY, h: 100, st: 70 },
      { how: 'block', attackerID: ENEMY, h: 100, st: 40 },
      { how: 'block', attackerID: ENEMY, h: 100, st: 10 },
      { how: 'break', attackerID: ENEMY, h: 86, st: broken.st },
    ]);
    const breakAt = heroes.findIndex(({ act }) => act === 'stagger');
    const raisedAt = heroes.findIndex(({ act }) => act === 'guard');
    for (const { act, h } of heroes.slice(raisedAt, breakAt)) expect({ act, h }).toEqual({ act: 'guard', h: 100 });
    expect(heroes[breakAt]).toMatchObject({ h: 86 });
  }
});

test('AC1.7: letting go of the button anywhere lowers the guard, and so does a loss of focus', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expect.poll(() => heroOf(bob, 'Alice')).toBeDefined();
  // Whether the menu of the browser was kept closed, each time that it was asked for
  await alice.evaluate(() => {
    window.menusBlocked = [];
    window.addEventListener('contextmenu', (e) => window.menusBlocked.push(e.defaultPrevented));
  });
  const act = async () => (await heroOf(bob, 'Alice')).act;
  const canvas = await alice.locator('canvas').boundingBox();
  const middle = [canvas.x + canvas.width / 2, canvas.y + canvas.height / 2];
  const raise = async () => {
    await alice.mouse.move(...middle);
    await alice.mouse.down({ button: 'right' });
    await expect.poll(act).toBe('guard');
  };

  // Beside the canvas
  await raise();
  const title = await alice.getByText('Player Name: Alice').boundingBox();
  await alice.mouse.move(title.x + 5, title.y + 5);
  await alice.mouse.up({ button: 'right' });
  await expect.poll(act).toBe('');
  const menus = await alice.evaluate(() => window.menusBlocked);
  expect(menus.length).toBeGreaterThan(0);
  expect(menus.every(Boolean)).toBe(true);

  // Over a window that has opened meanwhile, on which a press raises nothing
  await raise();
  await alice.keyboard.press('i');
  const inventory = alice.getByRole('dialog', { name: 'Inventory' });
  await expect(inventory).toBeVisible();
  const box = await inventory.boundingBox();
  await alice.mouse.move(box.x + box.width / 2, box.y + 10);
  await alice.mouse.up({ button: 'right' });
  await expect.poll(act).toBe('');
  await alice.mouse.down({ button: 'right' });
  // Long enough for a guard that should not come up
  await alice.waitForTimeout(300);
  expect(await act()).toBe('');
  await alice.mouse.up({ button: 'right' });
  await alice.keyboard.press('i');
  await expect(inventory).toBeHidden();

  // The browser tells the page only that another window has the focus, not of the release there
  await raise();
  await alice.evaluate(() => window.dispatchEvent(new Event('blur')));
  await expect.poll(act).toBe('');
  await alice.mouse.up({ button: 'right' });
});

test('AC2.1: a guard raised just before the blow parries it, and the skeleton stands open for two strikes', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await goOutside(alice, 'Alice');
  const [fight, bobsFight] = [await noteFight(alice, 'Alice'), await noteFight(bob, 'Alice')];

  // The club falls 450 ms after it goes up. A page that is slow presses too early or too late, so the next press
  // comes later or earlier. Between two of them there are more than the 500 ms that a parry needs
  let pressAfterMs = 350;
  let parried;
  for (let attempt = 0; attempt < 8 && !parried; attempt++) {
    // Not in a wind-up that runs already
    await alice.waitForFunction(() => window.windupMs() === null, null, { timeout: 15_000 });
    await alice.waitForFunction(() => window.windupMs() !== null, null, { timeout: 15_000, polling: 'raf' });
    await aimAtEnemy(alice);
    const before = (await fight()).defended.length;
    await alice.waitForFunction((ms) => window.windupMs() === null || window.windupMs() >= ms, pressAfterMs, { polling: 'raf' });
    const { h, st } = await heroOf(alice, 'Alice');
    await alice.mouse.down({ button: 'right' });
    await alice.waitForFunction(() => window.windupMs() === null);
    await alice.mouse.up({ button: 'right' });
    const met = (await fight()).defended[before];
    if (met?.how === 'parry') {
      parried = met;
      expect({ h: met.h, isSpent: met.st < st }).toEqual({ h, isSpent: false });
    }
    pressAfterMs += met ? 50 : -70;
  }
  expect(parried, JSON.stringify((await fight()).defended)).toBeDefined();

  // Every state of the enemy in its stagger, on each page
  const staggers = async (read) => {
    const { enemies } = await read();
    const from = enemies.findIndex(({ act }) => act === 'stagger');
    const states = from < 0 ? [] : enemies.slice(from);
    const end = states.findIndex(({ act }) => act !== 'stagger');
    return { states: end < 0 ? states : states.slice(0, end), isOver: end >= 0 };
  };
  await expect.poll(async () => {
    if ((await staggers(fight)).states.length < 3) await strike(alice, ENEMY);
    return (await staggers(fight)).isOver;
  }, { intervals: [100], timeout: 15_000 }).toBe(true);
  await expect.poll(async () => (await staggers(bobsFight)).isOver).toBe(true);
  for (const read of [fight, bobsFight]) {
    const { states } = await staggers(read);
    // It stands, and its health falls blow by blow
    expect(new Set(states.map(({ x, y }) => `${x} ${y}`)).size).toBe(1);
    expect(new Set(states.map(({ h }) => h)).size, JSON.stringify(states)).toBeGreaterThanOrEqual(3);
  }
});

// Notes in the page, from now on, each blow that reaches an enemy, whether its guard met it (how) or it did damage,
// with the state of the enemy after it and the direction to each hero from where the enemy looks; and each value
// of its act. Returns a function that reads the notes
async function noteBlowsAt(page, id) {
  await page.evaluate((id) => {
    const { gameStateManager } = window.gameInstance;
    window.blowsAt = { blows: [], acts: [] };
    const states = () => Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState);
    const note = (data) => {
      const enemy = gameStateManager.gameObjects[id]?.serverState;
      if (data.objectID !== id || !enemy) return;
      const off = Object.fromEntries(states().filter(({ objectType }) => objectType === 'hero').map(({ name, x, y }) => {
        const turned = Math.atan2(y - enemy.y, x - enemy.x) - enemy.dir;
        return [name, Math.abs(Math.atan2(Math.sin(turned), Math.cos(turned)))];
      }));
      const by = gameStateManager.gameObjects[data.attackerID]?.serverState.name;
      window.blowsAt.blows.push({ by, how: data.how ?? 'hit', damage: data.damage ?? 0, act: enemy.act, h: enemy.h, st: enemy.st, off });
    };
    for (const name of ['handleActorDefended', 'handleActorHit']) {
      const handle = gameStateManager[name].bind(gameStateManager);
      gameStateManager[name] = (data) => {
        note(data);
        handle(data);
      };
    }
    const look = () => {
      const { act } = gameStateManager.gameObjects[id]?.serverState ?? {};
      if (act !== undefined && act !== window.blowsAt.acts.at(-1)) window.blowsAt.acts.push(act);
      requestAnimationFrame(look);
    };
    look();
  }, id);
  return () => page.evaluate(() => window.blowsAt);
}

// Half of what the guard covers, in rad
const GUARD_HALF_ARC = 1.2;

test('AC1.1 of the shieldbearer: two players kill it, one in front of its guard and one behind it', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await Promise.all([runToShieldbearer(alice, 'Alice'), runToShieldbearer(bob, 'Bob', { x: 1180, y: 300 })]);
  const [blows, bobsBlows] = [await noteBlowsAt(alice, SHIELDBEARER), await noteBlowsAt(bob, SHIELDBEARER)];
  const [players, readers] = [{ Alice: alice, Bob: bob }, { Alice: blows, Bob: bobsBlows }];

  // It goes for whoever it saw first, and keeps to that one: the player in front, who stands under a guard. The
  // players stand apart, so that it looks at only one of them
  let front;
  await expect.poll(async () => {
    const enemy = await enemyOf(alice, SHIELDBEARER);
    const near = [];
    const lookedAt = [];
    for (const name of Object.keys(players)) {
      const { x, y } = await heroOf(alice, name);
      if (Math.hypot(x - enemy.x, y - enemy.y) < 60) near.push(name);
      if (Math.cos(Math.atan2(y - enemy.y, x - enemy.x) - enemy.dir) > 0.95) lookedAt.push(name);
    }
    if (enemy.eng && lookedAt.length === 1 && near.includes(lookedAt[0])) [front] = lookedAt;
    return front;
  }, { intervals: [30], timeout: 15_000 }).toBeDefined();
  const behind = front === 'Alice' ? 'Bob' : 'Alice';
  await aimAtEnemy(players[front], SHIELDBEARER);
  await players[front].mouse.down({ button: 'right' });

  // The other one goes behind it, and strikes while it guards towards the first
  const flanked = ({ by, how, damage, act, off }) => by === behind && how === 'hit' && damage === 25 && act === 'guard'
    && off[front] < GUARD_HALF_ARC && off[behind] > GUARD_HALF_ARC;
  const page = players[behind];
  await expect.poll(async () => {
    const [enemy, first, second] = [await enemyOf(page, SHIELDBEARER), await heroOf(page, front), await heroOf(page, behind)];
    const [offX, offY] = [enemy.x - first.x, enemy.y - first.y];
    const apart = Math.hypot(offX, offY);
    const [toX, toY] = [second.x - enemy.x, second.y - enemy.y];
    // Anywhere on the far side of it that is in reach
    const isBehind = Math.hypot(toX, toY) < STRIKE_FROM_PX && (toX * offX + toY * offY) / apart > 10;
    if (!isBehind) {
      await headFor(page, second, { x: enemy.x + 34 * offX / apart, y: enemy.y + 34 * offY / apart });
    } else {
      await letGo(page);
      // One blow at a time, or it would be dead before the one in front has harmed it
      if (enemy.act === 'guard' && second.sw === '') await strike(page, SHIELDBEARER);
    }
    return (await readers[behind]()).blows.some(flanked);
  }, { intervals: [30], timeout: 30_000 }).toBe(true);
  await letGo(page);
  await players[front].mouse.up({ button: 'right' });
  // The other page has the same blow
  await expect.poll(async () => (await readers[front]()).blows.some(flanked)).toBe(true);

  // Then both strike until it is dead. The one in front begins, so that it is the kill of both
  await expect.poll(async () => {
    await strikeInReach(players[front], front, SHIELDBEARER);
    if ((await blows()).blows.some(({ by, damage }) => by === front && damage > 0)) await strikeInReach(page, behind, SHIELDBEARER);
    return (await enemyOf(alice, SHIELDBEARER)).dead;
  }, { intervals: [50], timeout: 30_000 }).toBe(true);
  for (const seenBy of [alice, bob]) {
    await expect.poll(async () => (await enemyOf(seenBy, SHIELDBEARER)).dead).toBe(true);
    for (const name of ['Alice', 'Bob']) await expect.poll(async () => (await heroOf(seenBy, name)).kills).toBe(1);
  }
});

test('AC1.2 of the shieldbearer: a player alone breaks its guard from the front, sees it stagger, and kills it', async ({ newPlayerPage }) => {
  test.setTimeout(90_000);
  const alice = await newPlayerPage();
  await createGame(alice, 'Alice');
  await expect.poll(() => heroOf(alice, 'Alice')).toBeDefined();
  await runToShieldbearer(alice, 'Alice');
  const notes = await noteBlowsAt(alice, SHIELDBEARER);
  // Not while it attacks: four blows in one of its attacks kill it with its guard whole
  await expect.poll(async () => {
    if ((await enemyOf(alice, SHIELDBEARER)).act === 'guard') await strikeInReach(alice, 'Alice', SHIELDBEARER);
    return (await notes()).blows.some(({ how }) => how === 'break');
  }, { intervals: [30], timeout: 30_000 }).toBe(true);
  await expect.poll(async () => {
    await strikeInReach(alice, 'Alice', SHIELDBEARER);
    return (await enemyOf(alice, SHIELDBEARER)).dead;
  }, { intervals: [30], timeout: 30_000 }).toBe(true);

  const { blows, acts } = await notes();
  const broken = blows.findIndex(({ how }) => how === 'break');
  expect(broken, JSON.stringify(blows)).toBeGreaterThan(0);
  // Until then the guard held blow after blow, for stamina and not for health
  const blocked = blows.slice(0, broken).filter(({ how }) => how === 'block');
  expect(blocked.length).toBeGreaterThanOrEqual(2);
  for (const { off } of [...blocked, blows[broken]]) expect(off.Alice).toBeLessThan(GUARD_HALF_ARC);
  let health = 100;
  for (const { how, damage, h } of blows) {
    if (how === 'block') expect(h).toBe(health);
    // The state that comes with a break has what got through already
    if (how === 'hit') expect(h).toBe(health -= damage);
  }
  expect(acts.slice(acts.indexOf('guard'))).toContain('stagger');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).kills).toBe(1);
});
