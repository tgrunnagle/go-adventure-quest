import {
  createGame, expect, expectPlayers, expectShown, expectStrikes, heldObjects, heroOf, joinGame, test,
} from './game.js';
import { enemyOf, KEYS_TO, runAlong, runToLever, strike, walkToPlace, weaponOf } from './quest.js';

// The test of #67: two players fight the Warden in its hall in the Crypt, and get what it leaves

const WARDEN = 'enemy-crypt-27-68';
// The start of the Crypt is north of the gate, and the fire where the dead come back is south of it, above the hall
const NORTH_OF_GATE = { x: 930, y: 620 };
const FIRE = { x: 870, y: 800 };
// The way into the hall, which begins at y = 940, is from x = 900 to 980
const DOOR = { x: 940, y: 860 };
const HALL_TOP = 940;
const MOST_SWORD_DAMAGE = 28;
// Of the main quest (see backend/pkg/quest/story.json)
const LAST_WORDS = 'Then you hold it.';
const GOAL = 'Cross the Moor and end what stirs in the Crypt';
const NEXT_GOAL = 'Follow the bells into the Drowned Parish';
const wayOnIsOpen = async (page) => (await heldObjects(page, 'gate')).find(({ id }) => id === 'gate-crypt-way-on').open;

// Notes in the page from now on: who hits whom in the fight with the Warden, and with which attack of it, what the page
// shows of its health, and how it draws the wind-ups of its attacks
async function noteBoss(page) {
  await page.evaluate((WARDEN) => {
    const { gameStateManager } = window.gameInstance;
    const noted = { shown: [], blows: [], harm: [], windUps: {} };
    window.boss = noted;
    const nameOf = (id) => gameStateManager.gameObjects[id]?.serverState.name;
    // Not that of the game's own context, which shownTexts() replaces
    const { fillText } = CanvasRenderingContext2D.prototype;
    CanvasRenderingContext2D.prototype.fillText = function (text, ...args) {
      const health = /^(\d+) \/ 1000$/.exec(text);
      if (health && noted.shown.at(-1) !== Number(health[1])) noted.shown.push(Number(health[1]));
      fillText.call(this, text, ...args);
    };
    const handle = gameStateManager.handleActorHit.bind(gameStateManager);
    gameStateManager.handleActorHit = (data) => {
      if (data.objectID === WARDEN) noted.blows.push({ by: nameOf(data.attackerID), damage: data.damage });
      if (data.attackerID === WARDEN) noted.harm.push(`${nameOf(data.objectID)} ${gameStateManager.gameObjects[WARDEN].serverState.atk}`);
      handle(data);
    };
    const look = () => {
      const warden = gameStateManager.gameObjects[WARDEN];
      if (warden?.serverState.sw === 'windup') {
        const { frame, angle } = warden.weaponPose('windup', 0);
        noted.windUps[warden.serverState.atk] = `${warden.sprite} ${frame} ${angle.toFixed(1)}`;
      }
      requestAnimationFrame(look);
    };
    look();
  }, WARDEN);
}

// Lets the hero of a player fight the Warden until that is dead, by the page itself: a call to it for each step takes too
// long to dodge. The hero stands where each attack of the Warden can hurt it until that has done so once. From then on it
// steps out of their way, and strikes from close by. If it dies, it comes back from the fire
const fight = (page, name) => page.evaluate(([name, WARDEN, HALL_TOP, DOOR, KEYS_TO]) => new Promise((resolve, reject) => {
  const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
  const deadline = Date.now() + 150_000;
  const held = new Set();
  const hold = (wanted) => {
    for (const key of ['w', 'a', 's', 'd']) {
      if (wanted.includes(key) === held.has(key)) continue;
      window.dispatchEvent(new KeyboardEvent(held.has(key) ? 'keyup' : 'keydown', { key }));
      if (!held.delete(key)) held.add(key);
    }
  };
  // Of the eight directions the nearest to a way over the ground
  const walk = (x, y) => {
    const far = Math.max(Math.abs(x), Math.abs(y)) * 0.4;
    hold(KEYS_TO[[x, y].map(off => (Math.abs(off) > far ? Math.sign(off) : 0)).join()]);
  };
  const strikeAt = (place) => {
    const { x, y } = gameStateManager.camera.toCanvas(place);
    const rect = canvas.getBoundingClientRect();
    const at = {
      button: 0, bubbles: true,
      clientX: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      clientY: rect.top + canvas.clientTop + (y - 18) * canvas.clientHeight / canvasSizeY,
    };
    for (const type of ['mousemove', 'mousedown', 'mouseup']) canvas.dispatchEvent(new MouseEvent(type, at));
  };
  const look = () => {
    const states = Object.values(gameStateManager.gameObjects).map(({ serverState }) => serverState);
    const [hero, warden] = [states.find(state => state.objectType === 'hero' && state.name === name), states.find(({ id }) => id === WARDEN)];
    if (warden?.dead || Date.now() > deadline) {
      hold('');
      if (warden?.dead) resolve();
      else reject(new Error(`${name} has not beaten the Warden, which has health ${warden?.h}`));
      return;
    }
    setTimeout(look, 20);
    if (!hero || hero.dead) {
      hold('');
      return;
    }
    if (hero.y < HALL_TOP + 30) {
      walk(Math.abs(hero.x - DOOR.x) > 15 ? DOOR.x - hero.x : 0, Math.abs(hero.x - DOOR.x) > 25 ? 0 : 1);
      return;
    }
    if (!warden) return;
    const [offX, offY] = [warden.x - hero.x, warden.y - hero.y];
    const distance = Math.hypot(offX, offY);
    const lacks = (attack) => !window.boss.harm.includes(`${name} ${attack}`);
    if (lacks('charge') && (distance > 110 || !lacks('sweep'))) {
      // Where it charges, from 120 to 270 px away, and there still. To get farther away, to the end of the hall that is
      // farther from it, so that no wall is in the way
      if (distance > 250) walk(offX, offY);
      else if (distance < 150) walk((warden.x < 560 ? 960 : 160) - hero.x, 1360 - hero.y);
      else hold('');
      return;
    }
    const isComing = warden.sw === 'windup' || warden.sw === 'strike';
    if (isComing && warden.atk === 'sweep' && !lacks('sweep')) {
      // Out of its reach
      if (distance < 105) walk(-offX, -offY);
      else hold('');
      return;
    }
    if (isComing && warden.atk === 'charge' && !lacks('charge')) {
      // Off its way, to the side where the hero is
      const [aheadX, aheadY] = [Math.cos(warden.dir), Math.sin(warden.dir)];
      const aside = -offX * -aheadY + -offY * aheadX;
      const side = aside < 0 ? -1 : 1;
      if (Math.abs(aside) < 60) walk(-aheadY * side, aheadX * side);
      else hold('');
      return;
    }
    if (distance > 62) {
      walk(offX, offY);
      return;
    }
    hold('');
    if (!hero.sw && hero.st >= 15) strikeAt(warden);
  };
  look();
}), [name, WARDEN, HALL_TOP, DOOR, KEYS_TO]);

// Longer than a browser test should take: a boss with 1000 health needs 40 blows, and only a hero that has gone all the way
// to the lever of the gate, 17 s, or through the gate gets to its hall
test('AC1.1, AC2.1: two players beat the Warden, and one takes and swings its greatsword', async ({ newPlayerPage }) => {
  test.setTimeout(300_000);
  const alice = await newPlayerPage();
  const room = await createGame(alice, 'Alice', 'crypt');
  const bob = await joinGame(newPlayerPage, 'Bob', room);
  const pages = [alice, bob];
  for (const page of pages) await expectPlayers(page, ['Alice', 'Bob']);

  // Bob opens the gate for Alice
  await walkToPlace(alice, 'Alice', NORTH_OF_GATE);
  await runToLever(bob, 'Bob');
  await Promise.all([runAlong(alice, 'Alice', [{ x: 930, y: 760 }, FIRE]), runAlong(bob, 'Bob', [FIRE])]);
  for (const page of pages) await noteBoss(page);
  await runAlong(alice, 'Alice', [DOOR, { x: 940, y: 990 }]);
  await runAlong(bob, 'Bob', [DOOR, { x: 940, y: 990 }]);
  await expectShown(pages, 'The Warden', GOAL);
  for (const page of pages) expect(await wayOnIsOpen(page)).toBe(false);

  await Promise.all([fight(alice, 'Alice'), fight(bob, 'Bob')]);
  // AC2.1 of #123: his last words and the new goal. That it is announced after them is in frontend/tests/story.test.mjs
  await expectShown(pages, LAST_WORDS, NEXT_GOAL);
  // AC1.2 of #127: the way on to the Parish opens as he falls
  for (const page of pages) await expect.poll(() => wayOnIsOpen(page)).toBe(true);
  for (const page of pages) {
    await expect.poll(async () => (await enemyOf(page, WARDEN)).dead).toBe(true);
    const { shown, blows, harm, windUps } = await page.evaluate(() => window.boss);
    // The bar has fallen by the blows of both together, but for the last one of each, with which the bar can go away. So it
    // fell with those of either: without them it would have fallen by less
    const fell = shown.reduce((sum, health, i) => sum + Math.max(0, (shown[i - 1] ?? 1000) - health), 0);
    const dealt = blows.reduce((sum, { damage }) => sum + damage, 0);
    expect(fell, `of ${dealt} dealt`).toBeGreaterThanOrEqual(dealt - 2 * MOST_SWORD_DAMAGE);
    for (const name of ['Alice', 'Bob']) {
      expect(blows.filter(({ by }) => by === name).length, `blows of ${name}`).toBeGreaterThan(3);
      expect(harm).toEqual(expect.arrayContaining([`${name} sweep`, `${name} charge`]));
    }
    expect(Object.keys(windUps).sort()).toEqual(['charge', 'sweep']);
    expect(windUps.charge).not.toBe(windUps.sweep);
  }

  const swordOf = async (page) => (await heldObjects(page, 'item')).find(({ kind }) => kind === 'greatsword');
  for (const page of pages) await expect.poll(async () => (await swordOf(page))?.own).toBe('');
  await expect.poll(async () => (await heroOf(alice, 'Alice')).dead, { timeout: 15_000 }).toBe(false);
  if ((await heroOf(alice, 'Alice')).y < HALL_TOP) await runAlong(alice, 'Alice', [DOOR, { x: 940, y: 990 }]);
  await walkToPlace(alice, 'Alice', await swordOf(alice));
  await expectShown([alice], 'E: Greatsword');
  await alice.keyboard.press('e');
  await expect.poll(async () => (await swordOf(alice)).own).toBe((await heroOf(alice, 'Alice')).id);
  await alice.keyboard.press('q');
  await expectShown([alice], 'Weapon: Greatsword');
  await expect.poll(() => weaponOf(bob, 'Alice')).toBe('greatsword');
  await expectStrikes(alice, 'Alice', () => strike(alice, WARDEN), bob);
  expect(await bob.evaluate((id) => window.gameInstance.gameStateManager.gameObjects[id].weaponPose('windup', 0).frame, (await heroOf(bob, 'Alice')).id))
    .toBe('greatsword');
});
