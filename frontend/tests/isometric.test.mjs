import assert from 'node:assert/strict';
import { test } from 'node:test';

import { wrapAngle } from '../public/Aim.js';
import { groundOval, project, projectAngle, unproject, unprojectAngle } from '../public/Camera.js';

const near = (actual, expected, message, tolerance = 1e-9) => assert.ok(
    Math.hypot(actual.x - expected.x, actual.y - expected.y) <= tolerance, `${message}: ${JSON.stringify(actual)} is not ${JSON.stringify(expected)}`);

test('east is down to the right, south down to the left, and a cell is a diamond of 28 by 14 px', () => {
    near(project({ x: 20, y: 0 }), { x: 14, y: 7 }, 'east');
    near(project({ x: 0, y: 20 }), { x: -14, y: 7 }, 'south');
    near(project({ x: 20, y: 20 }), { x: 0, y: 14 }, 'the opposite corner');
    const [halfWidth, halfHeight] = groundOval(10);
    assert.ok(Math.abs(halfWidth - 2 * halfHeight) < 1e-9, 'a circle on the ground is twice as wide as high');
    for (let i = 0; i < 16; i++) {
        const dir = i * Math.PI / 8;
        const way = project({ x: Math.cos(dir), y: Math.sin(dir) });
        assert.ok(Math.abs(wrapAngle(projectAngle(dir) - Math.atan2(way.y, way.x))) < 1e-9);
        assert.ok(Math.abs(wrapAngle(unprojectAngle(projectAngle(dir)) - dir)) < 1e-9);
        assert.ok(Math.abs(way.x) <= halfWidth / 10 + 1e-9 && Math.abs(way.y) <= halfHeight / 10 + 1e-9);
    }
    near(unproject(project({ x: 123.4, y: 567.8 })), { x: 123.4, y: 567.8 }, 'there and back');
});
