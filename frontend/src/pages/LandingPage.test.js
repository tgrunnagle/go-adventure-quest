import { act, fireEvent, render, screen } from '@testing-library/react';
import App from '../App';
import { createGame, joinGame } from '../Api';
import { rememberWorld } from '../worlds';

// What the menu of the lobby and its forms show while the server takes its time, and after it refused. The whole app is the
// real one but for the server, whose answers come from a stand-in for Api.js, and the game engine
jest.mock('../Api', () => ({ createGame: jest.fn(), joinGame: jest.fn() }));

const button = (name) => screen.getByRole('button', { name });
const pressEscape = () => fireEvent.keyDown(document.activeElement, { key: 'Escape' });

// Leaves a request without an answer, and returns what refuses it
const hold = (request) => {
  let reject;
  request.mockImplementation(() => new Promise((_, fail) => { reject = fail; }));
  return (error) => act(async () => reject(Object.assign(new Error(error), { response: { status: 409, data: { error } } })));
};

const fillAndSend = async () => {
  fireEvent.click(button('Create New World'));
  fireEvent.change(screen.getByLabelText('World Name'), { target: { value: 'Dusk' } });
  fireEvent.change(screen.getByLabelText('Your Name'), { target: { value: 'Alice' } });
  await act(async () => fireEvent.click(button('Start Game')));
};

beforeEach(() => {
  // The page writes each refusal to the console
  jest.spyOn(console, 'error').mockImplementation(() => {});
  window.gameInstance = { exitGame: jest.fn(() => Promise.resolve()) };
  window.localStorage.clear();
  window.history.pushState(null, '', '/');
});

afterEach(() => {
  console.error.mockRestore();
  delete window.gameInstance;
});

test('while a form is being sent Back and Escape do nothing, and after a refusal they work', async () => {
  const refuse = hold(createGame);
  render(<App />);
  await fillAndSend();
  expect(button('Creating...')).toBeDisabled();
  expect(button('Back')).toBeDisabled();
  pressEscape();
  expect(screen.getByLabelText('World Name')).toHaveValue('Dusk');

  await refuse('The server is full');
  expect(screen.getByText('The server is full')).toBeInTheDocument();
  expect(button('Back')).toBeEnabled();
  pressEscape();
  expect(screen.queryByLabelText('World Name')).toBeNull();
  expect(button('Create New World')).toHaveFocus();
});

test.each([
  ['the same form', 'Create New World', 'World Name'],
  ['the other form', 'Join Existing World', 'World Code'],
])('the error of a form is gone when %s is opened after Back', async (_, name, field) => {
  const refuse = hold(createGame);
  render(<App />);
  await fillAndSend();
  await refuse('The server is full');
  fireEvent.click(button('Back'));
  expect(screen.queryByText('The server is full')).toBeNull();
  fireEvent.click(button(name));
  expect(screen.getByLabelText(field)).toHaveFocus();
  expect(screen.queryByText('The server is full')).toBeNull();
});

test('while Continue opens a world it says so, and no button of the menu can be pressed', async () => {
  rememberWorld({ code: 'CODE', name: 'Dusk', password: 'PASSWORD', playerName: 'Alice', playerId: 'first' });
  const refuse = hold(joinGame);
  render(<App />);
  await act(async () => fireEvent.click(button('Continue Dusk')));
  expect(joinGame).toHaveBeenCalledWith({ playerName: 'Alice', roomCode: 'CODE', roomPassword: 'PASSWORD' });
  expect(button('Opening... Dusk')).toBeDisabled();
  const names = ['Play Dusk', 'Remove Dusk', 'Create New World', 'Join Existing World'];
  names.forEach(name => expect(button(name)).toBeDisabled());

  await refuse('Room is full');
  ['Continue Dusk', ...names].forEach(name => expect(button(name)).toBeEnabled());
});
