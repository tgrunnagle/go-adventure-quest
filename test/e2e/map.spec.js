import {
  createGame, expect, expectPlayerMoves, expectStrikes, expectZone, heroOf, openRoomSettings, roomSettings, startTwoPlayerGame, test,
} from './game.js';
import { goToMoor, runAlong, walkTo } from './quest.js';

// Tests of #65: the map of the zone, which shows where the other players are

const VALE = { x: 2000, y: 1500 };
const MOOR = { x: 2400, y: 1800 };
// The width of what the page shows of a zone
const SCREEN_X = 800;
// How long the map may be behind
const SOON = { timeout: 1000, intervals: [50] };

const mapWindow = (page) => page.getByRole('dialog', { name: 'Map', exact: true });
const mapButton = (page) => page.getByRole('button', { name: 'Map (M)' });
const listed = (page) => mapWindow(page).getByRole('listitem');

async function openMap(page) {
  await mapButton(page).waitFor();
  await page.keyboard.press('m');
  await expect(mapWindow(page)).toBeVisible();
}

// Where the map draws each mark in one frame, by its name, in places of the zone. A mark is drawn around its place, from
// which its name is a little off
const drawnMarks = (page) => page.evaluate(() => new Promise((resolve) => {
  const { zoneMapCanvas: canvas, gameStateManager: { worldSizeX, worldSizeY } } = window.gameInstance;
  const ctx = canvas.getContext('2d');
  const marks = {};
  // The game has requested its callback for this frame and the next one before these run
  requestAnimationFrame(() => {
    ctx.fillText = function (text, ...args) {
      const { e, f } = this.getTransform();
      // The map is turned as the game is: the zone is a diamond, which touches all four edges
      const [toEast, toSouth] = [e / canvas.width * (worldSizeX + worldSizeY) - worldSizeY, f / canvas.height * (worldSizeX + worldSizeY)];
      marks[text] = { x: (toSouth + toEast) / 2, y: (toSouth - toEast) / 2 };
      CanvasRenderingContext2D.prototype.fillText.call(this, text, ...args);
    };
    requestAnimationFrame(() => {
      delete ctx.fillText;
      resolve(marks);
    });
  });
}));

// What the map shows of the ground that it is drawn over: how large the zone is, whether it keeps its proportions, and the
// share of the walls that the page holds and of the free ground that look like a wall
const drawnOutline = (page) => page.evaluate(() => new Promise((resolve) => {
  requestAnimationFrame(() => {
    const { zoneMapCanvas: canvas, canvas: game, gameStateManager: { worldSizeX: x, worldSizeY: y, gameObjects } } = window.gameInstance;
    const { data } = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height);
    const isWall = (atX, atY) => {
      const [column, row] = [Math.floor((atX - atY + y) / (x + y) * canvas.width), Math.floor((atX + atY) / (x + y) * canvas.height)];
      return data[(row * canvas.width + column) * 4 + 3] > 180;
    };
    const boxes = Object.values(gameObjects).filter(({ isBlock }) => isBlock).map(({ serverState: { pts } }) => {
      const [xs, ys] = [pts.map(({ X }) => X), pts.map(({ Y }) => Y)];
      return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)];
    });
    const share = (places) => places.filter(place => isWall(...place)).length / places.length;
    const free = [];
    for (let atX = 10; atX < x; atX += 20) {
      for (let atY = 10; atY < y; atY += 20) {
        if (!boxes.some(([left, top, right, bottom]) => atX > left && atX < right && atY > top && atY < bottom)) free.push([atX, atY]);
      }
    }
    const [shown, room] = [canvas.getBoundingClientRect(), game.getBoundingClientRect()];
    resolve({
      zone: { x, y },
      // Twice as wide as high, as the ground of the game looks
      hasProportions: Math.abs(shown.width / shown.height - 2) < 0.02,
      isOverGame: shown.left >= room.left && shown.right <= room.right && shown.top >= room.top && shown.bottom <= room.bottom,
      // The page knows the walls of the whole zone, which has some along each edge and many within
      isWhole: boxes.length > 20 && Math.min(...boxes.map(([left]) => left)) === 0 && Math.min(...boxes.map(([, top]) => top)) === 0
        && Math.max(...boxes.map(([, , right]) => right)) === x && Math.max(...boxes.map(([, , , bottom]) => bottom)) === y,
      hasWalls: share(boxes.map(([left, top, right, bottom]) => [(left + right) / 2, (top + bottom) / 2])) > 0.99,
      hasGround: share(free) < 0.03,
    });
  });
}));

const expectOutline = (page, zone) => expect.poll(() => drawnOutline(page))
  .toEqual({ zone, hasProportions: true, isOverGame: true, isWhole: true, hasWalls: true, hasGround: true });

// The mark of a player on the map of page is where its own page has its hero
const expectMarkAt = (page, mark, ownPage, name) => expect.poll(async () => {
  const [{ [mark]: drawn }, hero] = [await drawnMarks(page), await heroOf(ownPage, name)];
  return drawn ? Math.hypot(drawn.x - hero.x, drawn.y - hero.y) : Infinity;
}, SOON).toBeLessThan(5);

test('AC1.1: the map shows the outline of the whole Vale, and a player more than a screen away, who walks', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice: ann, bob } = await startTwoPlayerGame(newPlayerPage);
  // Past the skeletons outside the camp, too fast for them
  await runAlong(bob, 'Bob', [{ x: 250, y: 290 }, { x: 255, y: 364 }, { x: 1100, y: 364 }]);
  expect((await heroOf(bob, 'Bob')).x - (await heroOf(ann, 'Alice')).x).toBeGreaterThan(SCREEN_X);
  // Her page has no hero of his
  await expect.poll(() => heroOf(ann, 'Bob')).toBeUndefined();

  await openMap(ann);
  await expectOutline(ann, VALE);
  expect(Object.keys(await drawnMarks(ann)).sort()).toEqual(['Bob', 'You']);
  await expectMarkAt(ann, 'You', ann, 'Alice');
  await expectMarkAt(ann, 'Bob', bob, 'Bob');
  await expect(listed(ann)).toHaveCount(0);

  const { x } = (await drawnMarks(ann)).Bob;
  // From where he stands, which is past the place where he let go
  await walkTo(bob, 'Bob', 'x', (await heroOf(bob, 'Bob')).x + 80);
  await expectMarkAt(ann, 'Bob', bob, 'Bob');
  expect((await drawnMarks(ann)).Bob.x).toBeGreaterThan(x + 40);
});

test('AC1.2: the player walks and strikes with the map open, and M, the button and Close close it', async ({ newPlayerPage }) => {
  const ann = await newPlayerPage();
  const clicks = [];
  ann.on('websocket', socket => socket.on('framesent', ({ payload }) => {
    if (JSON.parse(payload).type === 'Click') clicks.push(payload);
  }));
  await createGame(ann, 'Ann');
  await openMap(ann);
  await expectPlayerMoves(ann, 'Ann');
  await expectMarkAt(ann, 'You', ann, 'Ann');
  clicks.length = 0;
  await mapWindow(ann).locator('canvas').click();
  await ann.waitForTimeout(200);
  expect(clicks).toEqual([]);
  // The canvas of the game is beside the map too
  await expectStrikes(ann, 'Ann', () => ann.locator('canvas.game-canvas').click({ position: { x: 15, y: 15 } }));
  await expect(mapWindow(ann)).toBeVisible();

  await ann.keyboard.press('m');
  await expect(mapWindow(ann)).toHaveCount(0);
  await mapButton(ann).click();
  await expect(mapWindow(ann)).toBeVisible();
  await mapButton(ann).click();
  await expect(mapWindow(ann)).toHaveCount(0);
  await mapButton(ann).click();
  await mapWindow(ann).getByRole('button', { name: 'Close' }).click();
  await expect(mapWindow(ann)).toHaveCount(0);

  await openRoomSettings(ann);
  const name = roomSettings(ann).getByLabel('World Name');
  await name.fill('');
  // Once, or a second M would close what the first one opened
  await name.press('m');
  await expect(name).toHaveValue('m');
  await expect(mapWindow(ann)).toHaveCount(0);
});

test('AC1.3: a player that goes to the Moor is listed with it and has no mark, and its open map shows the Moor', async ({ newPlayerPage }) => {
  test.setTimeout(60_000);
  const { alice: ann, bob } = await startTwoPlayerGame(newPlayerPage);
  await openMap(ann);
  await openMap(bob);
  await expectOutline(bob, VALE);
  await expect.poll(async () => Object.keys(await drawnMarks(ann)).sort()).toEqual(['Bob', 'You']);

  await goToMoor(bob, 'Bob');
  await expect(listed(ann)).toHaveText(['Bob: The Moor'], { timeout: SOON.timeout });
  expect(Object.keys(await drawnMarks(ann))).toEqual(['You']);
  await expectZone(bob, 'The Moor');
  await expect(mapWindow(bob)).toBeVisible();
  await expectOutline(bob, MOOR);
  await expectMarkAt(bob, 'You', bob, 'Bob');
  expect(Object.keys(await drawnMarks(bob))).toEqual(['You']);
  await expect(listed(bob)).toHaveText(['Alice: The Vale']);
});
