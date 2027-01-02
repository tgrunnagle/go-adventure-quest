import { act, renderHook } from '@testing-library/react';
import { api } from './Api';
import { RETRY_MS, useMaps } from './useMaps';

jest.mock('./login', () => ({ isLoginOn: false }));

const MAPS = [{ type: 'vale', name: 'Vale', fires: [] }];

beforeEach(() => jest.useFakeTimers());
afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

test('the maps are read once, when they are first needed, and again after an error', async () => {
  jest.spyOn(console, 'error').mockImplementation(() => {});
  const get = jest.spyOn(api, 'get').mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ data: { maps: MAPS } });
  const { result, rerender } = renderHook(({ isNeeded }) => useMaps(isNeeded), { initialProps: { isNeeded: false } });
  expect(get).not.toHaveBeenCalled();

  await act(async () => rerender({ isNeeded: true }));
  expect([get.mock.calls, result.current]).toEqual([[['/api/maps']], null]);
  await act(async () => { jest.advanceTimersByTime(RETRY_MS); });
  expect([get.mock.calls.length, result.current]).toEqual([2, MAPS]);

  await act(async () => rerender({ isNeeded: false }));
  await act(async () => rerender({ isNeeded: true }));
  await act(async () => { jest.advanceTimersByTime(10 * RETRY_MS); });
  expect([get.mock.calls.length, result.current]).toEqual([2, MAPS]);
});
