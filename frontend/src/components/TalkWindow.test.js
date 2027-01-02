import { fireEvent, render, screen, within } from '@testing-library/react';
import TalkWindow from './TalkWindow';

const line = (text, choices, selected = null) => ({
  name: 'Maren', text, got: null, selected, choices: choices.map((choice, i) => ({ id: `npc-maren.${text}.${i + 1}`, text: choice })),
});

const renderWindow = (talk) => {
  const [onChoose, onLeave] = [jest.fn(), jest.fn()];
  const windowWith = (shown) => <TalkWindow talk={shown} onChoose={onChoose} onLeave={onLeave} />;
  const { container, rerender } = render(windowWith(talk));
  return { container, onChoose, onLeave, show: (shown) => rerender(windowWith(shown)) };
};

// AC2.5
test('the choices are buttons with their key and their text, in order, and a click picks one', () => {
  const { onChoose, onLeave } = renderWindow(line('Sit by the fire.', ['Who are you?', 'Where to?', 'Goodbye.']));
  const talkWindow = screen.getByRole('dialog', { name: 'Maren' });
  expect(within(talkWindow).getByText('Sit by the fire.')).toBeTruthy();
  const buttons = within(talkWindow).getAllByRole('listitem').map(item => within(item).getByRole('button'));
  expect(buttons.map(button => button.textContent)).toEqual(['1 Who are you?', '2 Where to?', '3 Goodbye.']);
  buttons.forEach(button => fireEvent.click(button));
  expect(onChoose.mock.calls).toEqual([[0], [1], [2]]);
  expect(onLeave).not.toHaveBeenCalled();
  fireEvent.click(within(talkWindow).getByRole('button', { name: 'Leave (Esc)' }));
  expect(onLeave).toHaveBeenCalledTimes(1);
});

test('a line after a reward says what the hero got, in the window and to a screen reader, and the next one does not', () => {
  const { container, show } = renderWindow(line('Here, the sword is yours.', ['Thank you.']));
  const region = container.querySelector('[aria-live="polite"]');
  for (const [got, text] of [
    [{ xp: 150, weapon: 'Longsword' }, 'You got: 150 experience, Longsword'],
    [{ xp: 20, weapon: null }, 'You got: 20 experience'],
    [{ xp: 0, weapon: 'Longsword' }, 'You got: Longsword'],
  ]) {
    show({ ...line('Here, the sword is yours.', ['Thank you.']), got });
    expect(within(screen.getByRole('dialog', { name: 'Maren' })).getByText(text)).toBeTruthy();
    expect(region.textContent).toBe(`Maren: Here, the sword is yours. ${text}`);
  }
  show(line('Goodbye.', []));
  expect(container.textContent).not.toContain('You got');
  expect(region.textContent).toBe('Maren: Goodbye.');
});

test('only the choice that the controller is at is marked', () => {
  const { show } = renderWindow(line('Yes?', ['One', 'Two']));
  const marked = () => screen.getAllByRole('button').filter(button => button.hasAttribute('aria-current')).map(({ textContent }) => textContent);
  expect(marked()).toEqual([]);
  show(line('Yes?', ['One', 'Two'], 1));
  expect(marked()).toEqual(['2 Two']);
});

// AC2.5: a screen reader reads what changes in a region that was there before
test('the newest line is announced, by a region that outlasts the conversation', () => {
  const { container, show } = renderWindow(null);
  const region = container.querySelector('[aria-live="polite"]');
  expect(region.textContent).toBe('');
  expect(screen.queryByRole('dialog')).toBeNull();
  for (const text of ['Sit by the fire.', 'I keep it.']) {
    show(line(text, ['Goodbye.']));
    expect(container.querySelector('[aria-live]')).toBe(region);
    expect(region.textContent).toBe(`Maren: ${text}`);
  }
  show(null);
  expect(region.isConnected).toBe(true);
  expect(region.textContent).toBe('');
});
