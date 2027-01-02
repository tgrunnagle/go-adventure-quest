import { fireEvent, render, screen, within } from '@testing-library/react';
import HeroWindow from './HeroWindow';

const skill = (changes) => ({
  id: 'bash', name: 'Bash', rank: 1, lastRank: 5, now: '33\u201342 damage', next: '39\u201349', details: null, needsWeapon: null,
  canLearn: false, missing: [], canUnlearn: true, heldBy: null, slots: [false, false, true, false], ...changes,
});

const renderWindow = (...skills) => {
  const onAssign = jest.fn();
  const sheet = { level: 2, free: 0, attributes: [], freeSkills: 0, trees: [{ name: 'Blade', skills }] };
  render(<HeroWindow sheet={sheet} onAssign={onAssign} />);
  return onAssign;
};

test('a learned active skill has a button for each slot, which puts it there, or empties the slot that it is in', () => {
  const onAssign = renderWindow(skill());
  const slots = within(screen.getByRole('group', { name: 'Slot of Bash' })).getAllByRole('button');
  expect(slots.map(button => [button.getAttribute('aria-label'), button.getAttribute('aria-pressed')])).toEqual([
    ['Bash in slot 1', 'false'], ['Bash in slot 2', 'false'], ['Bash in slot 3', 'true'], ['Bash in slot 4', 'false'],
  ]);
  slots.forEach(button => fireEvent.click(button));
  expect(onAssign.mock.calls).toEqual([['bash', 1], ['bash', 2], [null, 3], ['bash', 4]]);
});

test('no other skill has such buttons', () => {
  renderWindow(skill({ id: 'edge', name: 'Sharp Edge', slots: null }));
  expect(screen.queryByRole('group')).toBeNull();
});
