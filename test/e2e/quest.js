// What the browser tests of the quest share
import { createGame, expect, expectInGame, fillJoinForm, submitJoinForm } from './game.js';

// The quest's first map
export const QUEST_MAP = 'vale';

// Keeps the Bot Service from controlling the enemies of the games that the page creates, for a test that
// needs them to follow their script. The lobby has no such choice, so it changes the page's request
export const scriptEnemies = (page) => page.route('**/api/createGame', (route) => {
  const request = route.request();
  if (request.method() !== 'POST') return route.continue();
  return route.continue({ postData: { ...request.postDataJSON(), scriptedEnemies: true } });
});

// A game whose enemies follow their script, whatever a trained model would do
export async function createQuest(page, name, map = QUEST_MAP) {
  await scriptEnemies(page);
  return createGame(page, name, map);
}

// The states of the objects that the game client in this page holds, as the server last sent them
export const heldObjects = (page, objectType) => page.evaluate((objectType) =>
  Object.values(window.gameInstance.gameStateManager.gameObjects)
    .map(object => object.serverState).filter(state => state.objectType === objectType), objectType);

export const heroOf = async (page, name) => (await heldObjects(page, 'hero')).find(hero => hero.name === name);
export const enemyOf = async (page, id) => (await heldObjects(page, 'enemy')).find(enemy => enemy.id === id);

export async function joinQuest(newPlayerPage, name, room) {
  const page = await newPlayerPage();
  await fillJoinForm(page, name, room);
  await submitJoinForm(page);
  await expectInGame(page, name);
  return page;
}

// Walks along one axis until the hero has passed a place on it
export async function walkTo(page, name, axis, place) {
  const start = (await heroOf(page, name))[axis];
  const isForward = place > start;
  const key = axis === 'x' ? (isForward ? 'd' : 'a') : (isForward ? 's' : 'w');
  await page.keyboard.down(key);
  await expect.poll(async () => {
    const at = (await heroOf(page, name))[axis];
    return isForward ? at >= place : at <= place;
  }, { intervals: [20], timeout: 15_000 }).toBe(true);
  await page.keyboard.up(key);
}

// Clicks on an enemy, where the page shows it
export async function strike(page, id) {
  const point = await page.evaluate((id) => {
    const { canvas, canvasSizeX, canvasSizeY, gameStateManager } = window.gameInstance;
    const state = gameStateManager.gameObjects[id]?.serverState;
    if (!state) return null;
    const { x, y } = gameStateManager.camera.toCanvas(state);
    const rect = canvas.getBoundingClientRect();
    return {
      x: rect.left + canvas.clientLeft + x * canvas.clientWidth / canvasSizeX,
      y: rect.top + canvas.clientTop + y * canvas.clientHeight / canvasSizeY,
    };
  }, id);
  if (point) await page.mouse.click(point.x, point.y);
}
