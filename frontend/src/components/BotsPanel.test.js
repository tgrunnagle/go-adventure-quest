import { act, render, screen, within } from '@testing-library/react';
import { listBots } from '@/Api';
import BotsPanel from './BotsPanel';

// The answers for the list come from a stand-in for Api.js, and the time from Jest
jest.mock('@/Api', () => ({ addBot: jest.fn(), listBots: jest.fn(), removeBot: jest.fn() }));

const BOT_1 = { botId: 'bot_1', playerName: 'Bot 1 (H)' };
const BOT_2 = { botId: 'bot_2', playerName: 'Bot 2 (E)' };

const onLoginEnded = () => {};
const panelFor = (isGameMaster) => <BotsPanel roomId="room" playerToken="token" isGameMaster={isGameMaster} onLoginEnded={onLoginEnded} />;

const refuse = (status) => listBots.mockRejectedValue(Object.assign(new Error(), { response: { status } }));

// Lets time pass, and the answers of the lists that are asked for meanwhile arrive
const pass = (ms) => act(async () => { jest.advanceTimersByTime(ms); });

const renderPanel = async (isGameMaster) => {
  const { rerender } = render(panelFor(isGameMaster));
  await pass(0);
  return { setGameMaster: (isGameMaster) => rerender(panelFor(isGameMaster)) };
};

const panel = () => screen.queryByRole('region', { name: 'Bots' });
const names = () => within(panel()).queryAllByRole('listitem').map(item => within(item).getByText(/^Bot/).textContent);
const buttons = () => screen.queryAllByRole('button').map(button => button.getAttribute('aria-label') ?? button.textContent);
const choice = () => screen.queryByRole('combobox', { name: 'Difficulty' });

beforeEach(() => jest.useFakeTimers());
afterEach(() => jest.useRealTimers());

test('AC3.1: asks for the list at once and then every 10 s, and shows what the newest answer has', async () => {
  listBots.mockResolvedValue([BOT_1]);
  await renderPanel(true);
  expect(listBots.mock.calls).toEqual([['room', 'token']]);
  expect(names()).toEqual(['Bot 1 (H)']);

  listBots.mockResolvedValue([BOT_1, BOT_2]);
  await pass(9999);
  expect(listBots).toHaveBeenCalledTimes(1);
  expect(names()).toEqual(['Bot 1 (H)']);
  await pass(1);
  expect(listBots).toHaveBeenCalledTimes(2);
  expect(names()).toEqual(['Bot 1 (H)', 'Bot 2 (E)']);

  listBots.mockResolvedValue([BOT_2]);
  await pass(10_000);
  expect(listBots).toHaveBeenCalledTimes(3);
  expect(names()).toEqual(['Bot 2 (E)']);
});

test('AC3.1: an answer that comes after that of a newer request is not shown', async () => {
  let answerFirst;
  listBots.mockReturnValueOnce(new Promise((resolve) => { answerFirst = resolve; }));
  listBots.mockResolvedValue([BOT_2]);
  await renderPanel(true);
  await pass(10_000);
  expect(names()).toEqual(['Bot 2 (E)']);
  await act(async () => answerFirst([BOT_1]));
  expect(names()).toEqual(['Bot 2 (E)']);
});

test('AC3.1: who is not the game master sees no panel without a bot, then the names alone, and the buttons once it is', async () => {
  listBots.mockResolvedValue([]);
  const { setGameMaster } = await renderPanel(false);
  expect(listBots).toHaveBeenCalledTimes(1);
  expect(panel()).toBeNull();

  listBots.mockResolvedValue([BOT_1, BOT_2]);
  await pass(10_000);
  expect(names()).toEqual(['Bot 1 (H)', 'Bot 2 (E)']);
  expect(buttons()).toEqual([]);
  expect(choice()).toBeNull();

  setGameMaster(true);
  expect(names()).toEqual(['Bot 1 (H)', 'Bot 2 (E)']);
  expect(buttons()).toEqual(['Remove Bot 1 (H)', 'Remove Bot 2 (E)', 'Add bot']);
  expect(choice()).toHaveValue('medium');
});

test('AC3.3: a 503 for the list hides the panel, and the next list shows it again', async () => {
  listBots.mockResolvedValue([BOT_1]);
  await renderPanel(true);
  expect(panel()).toBeVisible();

  refuse(503);
  await pass(10_000);
  expect(panel()).toBeNull();

  listBots.mockResolvedValue([BOT_1]);
  await pass(10_000);
  expect(names()).toEqual(['Bot 1 (H)']);
});

test('AC3.4: after a 409 the panel stays hidden, and a minute later the list was asked for once', async () => {
  refuse(409);
  await renderPanel(true);
  expect(panel()).toBeNull();

  // Would be shown if it were asked for
  listBots.mockResolvedValue([BOT_1]);
  await pass(60_000);
  expect(listBots).toHaveBeenCalledTimes(1);
  expect(panel()).toBeNull();
});
