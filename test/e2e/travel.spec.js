import { createGame, expect, expectShown, expectZone, heroOf, test } from './game.js';
import { goToMoor, runAlong, walkToPlace } from './quest.js';

// Tests of #124: heroes travel between the fires that they have touched

// The fire of the camp, and the nearest one of the Moor with a way to it from the arrival where no enemy sees the hero
const CAMP = { id: 'checkpoint-8-8', x: 170, y: 170 };
const MOOR_FIRE = { id: 'checkpoint-moor-105-60', x: 2110, y: 1210 };
const WAY = [{ x: 2180, y: 1010 }, { x: 2180, y: 1140 }, MOOR_FIRE];

const travelWindow = (page) => page.getByRole('dialog', { name: 'Travel' });
const checkpointIs = (page, id) => expect.poll(async () => (await heroOf(page, 'Alice'))?.cp).toBe(id);

test('AC1.1: a player touches two fires, and travels from the Moor to the camp of the Vale', async ({ page }) => {
  await createGame(page, 'Alice');
  await walkToPlace(page, 'Alice', CAMP);
  await checkpointIs(page, CAMP.id);
  // There is nowhere to go yet
  await page.keyboard.press('t');
  await expect(travelWindow(page)).toBeHidden();

  await goToMoor(page, 'Alice');
  await runAlong(page, 'Alice', WAY);
  await checkpointIs(page, MOOR_FIRE.id);
  await expectShown([page], 'T to travel');
  await page.keyboard.press('t');
  const moor = travelWindow(page).getByRole('region', { name: 'The Moor' });
  await expect(moor.getByRole('listitem')).toHaveText(['The Eastern MoorYou are here']);
  await travelWindow(page).getByRole('region', { name: 'The Vale' }).getByRole('button', { name: 'Travel to Lastlight' }).click();

  await expectZone(page, 'The Vale');
  await expect(travelWindow(page)).toBeHidden();
  await checkpointIs(page, CAMP.id);
  await expect.poll(async () => {
    const { x, y } = await heroOf(page, 'Alice');
    return Math.hypot(x - CAMP.x, y - CAMP.y);
  }).toBeLessThan(50);
});
