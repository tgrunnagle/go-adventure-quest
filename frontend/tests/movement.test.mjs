import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { Solids } from '../public/Movement.js';

const cases = JSON.parse(readFileSync(new URL('../../backend/pkg/engine/movement/testdata/slide_cases.json', import.meta.url)));

test('AC1.3: a hero slides to the same place as on the server, for every shared case', () => {
    assert.ok(cases.length >= 20);
    let slid = 0;
    for (const { name, solids, radius, from, move, want } of cases) {
        const shapes = solids.map(corners => corners.map(([X, Y]) => ({ X, Y })));
        const [x, y] = new Solids(shapes).slide(...from, radius, ...move);
        assert.ok(Math.hypot(x - want[0], y - want[1]) <= 0.01, `${name}: ${[x, y]} is not ${want}`);
        if (Math.hypot(from[0] + move[0] - want[0], from[1] + move[1] - want[1]) > 0.01) slid++;
    }
    // Else no solid would be in the way
    assert.ok(slid >= 20, `only ${slid} cases meet a solid`);
});
