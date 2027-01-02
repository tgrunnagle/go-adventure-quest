import { fireEvent, render, screen, within } from '@testing-library/react';
import TravelWindow from './TravelWindow';

// In the order of the server, which is that of the zones
const MAPS = [
  { type: 'vale', name: 'Vale', fires: [{ id: 'checkpoint-8-8', name: 'Lastlight' }, { id: 'checkpoint-56-29', name: 'The Ruined Hall' }] },
  { type: 'arena', name: 'Arena', fires: [] },
  { type: 'moor', name: 'Moor', fires: [{ id: 'checkpoint-moor-105-60', name: 'The Eastern Moor' }, { id: 'checkpoint-moor-44-14', name: 'The Northern Moor' }] },
];

const renderWindow = (travel, maps = MAPS) => {
  const [onTravel, onClose] = [jest.fn(), jest.fn()];
  const windowWith = (travel, maps) => (
    <TravelWindow travel={{ here: 'checkpoint-8-8', isHunted: false, ...travel }} maps={maps} onTravel={onTravel} onClose={onClose} />
  );
  const { rerender } = render(windowWith(travel, maps));
  return { onTravel, onClose, show: (travel, maps = MAPS) => rerender(windowWith(travel, maps)) };
};

// What the window lists, as { zone: [text of each fire] }
const listed = () => Object.fromEntries(screen.queryAllByRole('region').map(zone => [
  within(zone).getByRole('heading').textContent,
  within(zone).getAllByRole('listitem').map(({ textContent }) => textContent),
]));
const buttons = () => screen.getAllByRole('button', { name: /^Travel to/ });

// AC2.1
test('the touched fires are listed by zone and name, in the order of the zones, and one touched meanwhile comes in', () => {
  const { onTravel, onClose, show } = renderWindow({ fires: ['checkpoint-moor-105-60', 'checkpoint-8-8'] });
  expect(screen.getByRole('dialog', { name: 'Travel' })).toBeTruthy();
  expect(listed()).toEqual({ Vale: ['LastlightYou are here'], Moor: ['The Eastern MoorTravel'] });
  expect(Object.keys(listed())).toEqual(['Vale', 'Moor']);

  show({ fires: ['checkpoint-moor-105-60', 'checkpoint-8-8', 'checkpoint-56-29'] });
  expect(listed()).toEqual({ Vale: ['LastlightYou are here', 'The Ruined HallTravel'], Moor: ['The Eastern MoorTravel'] });
  expect(screen.queryByText('An enemy is after you')).toBeNull();

  buttons().forEach(button => fireEvent.click(button));
  expect(onTravel.mock.calls).toEqual([['checkpoint-56-29'], ['checkpoint-moor-105-60']]);
  expect(onClose).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Close (T)' }));
  expect(onClose).toHaveBeenCalledTimes(1);
});

// AC2.1
test('while an enemy is after the hero no fire can be picked, and the window says why', () => {
  const fires = ['checkpoint-8-8', 'checkpoint-56-29', 'checkpoint-moor-105-60'];
  const { onTravel, show } = renderWindow({ fires, isHunted: true });
  expect(screen.getByRole('status').textContent).toBe('An enemy is after you');
  expect(buttons().map(({ disabled }) => disabled)).toEqual([true, true]);
  buttons().forEach(button => fireEvent.click(button));
  expect(onTravel).not.toHaveBeenCalled();

  show({ fires });
  expect(screen.queryByRole('status')).toBeNull();
  fireEvent.click(buttons()[0]);
  expect(onTravel).toHaveBeenCalledWith('checkpoint-56-29');
});

test('before the names are there the window says so', () => {
  const { show } = renderWindow({ fires: ['checkpoint-8-8', 'checkpoint-56-29'] }, null);
  expect(screen.getByText('Loading the fires…')).toBeTruthy();
  expect(listed()).toEqual({});
  show({ fires: ['checkpoint-8-8', 'checkpoint-56-29'] });
  expect(screen.queryByText('Loading the fires…')).toBeNull();
  expect(Object.keys(listed())).toEqual(['Vale']);
});
