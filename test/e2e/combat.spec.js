import { expect, expectOnGround, expectPlayerMoves, expectShown, heldPlayers, shoot, startTwoPlayerGame, test } from './game.js';

const isDead = async (page, name) => (await heldPlayers(page)).find(player => player.name === name).dead;

// How long in ms the player's next death lasts. Timed in the page, since a check from here can come late
const nextDeathMs = (page, name) => page.evaluate(name => new Promise((resolve) => {
  let diedAt;
  const timer = setInterval(() => {
    const { dead } = Object.values(window.gameInstance.gameStateManager.gameObjects)
      .map(object => object.serverState).find(state => state.objectType === 'player' && state.name === name);
    if (dead) {
      diedAt ??= performance.now();
    } else if (diedAt !== undefined) {
      clearInterval(timer);
      resolve(performance.now() - diedAt);
    }
  }, 20);
}), name);

test('a player shoots another, both pages show the kill, and the victim respawns after 5 s and plays on', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expectOnGround(alice);
  const deathMs = nextDeathMs(alice, 'Bob');
  await shoot(alice, 'Alice', 'Bob');
  await Promise.all([
    // The arrow between the names is only in the kill feed
    expectShown([alice, bob], 'Alice', ' \u2192 ', 'Bob'),
    ...[alice, bob].map(page => expect.poll(() => isDead(page, 'Bob'), { intervals: [100] }).toBe(true)),
  ]);
  expect(await isDead(bob, 'Alice')).toBe(false);

  // The server respawns him 5 s after the death by its own clock, which in Docker's VM can run some
  // percent faster than this one
  expect(await deathMs).toBeGreaterThan(4_000);
  await expectPlayerMoves(bob, 'Bob', alice);
});

test('who kills the player that killed it last takes revenge', async ({ newPlayerPage }) => {
  const { alice, bob } = await startTwoPlayerGame(newPlayerPage);
  await expectOnGround(alice);
  await shoot(alice, 'Alice', 'Bob');
  await expect.poll(() => isDead(bob, 'Bob')).toBe(true);

  await expectOnGround(bob);
  await shoot(bob, 'Bob', 'Alice');
  await expectShown([alice, bob], 'Revenge!');
});
