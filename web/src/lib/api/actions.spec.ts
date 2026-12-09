import { describe, expect, it, vi } from 'vitest';
import { needsConfirm, postCardAction, switchAction } from './actions.js';
import { ACTION_NAMES, getValues, parseActions } from './integrations.js';

const json = (body: unknown, status = 200) =>
	vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status }));

describe('action vocabulary', () => {
	it('mirrors the Go list', () => {
		expect([...ACTION_NAMES]).toEqual([
			'toggle',
			'turn_on',
			'turn_off',
			'activate',
			'run',
			'press',
			'start',
			'stop',
			'restart',
			'pause',
			'resume',
			'pauseAll',
			'resumeAll',
			'pause5m',
			'pause30m',
			'pauseIndef',
			'resumeBlocking',
			'approve',
			'decline'
		]);
	});
});

describe('parseActions', () => {
	it('keeps known names and usable targets only', () => {
		expect(
			parseActions({
				'light.kitchen': ['toggle', 'turn_on', 'set_brightness', 7, 'turn_off', 'toggle'],
				'scene.evening': ['activate'],
				'sensor.x': ['bogus'],
				'lock.door': 'turn_on',
				'': ['run'],
				['a'.repeat(256)]: ['run']
			})
		).toEqual({
			'light.kitchen': ['toggle', 'turn_on', 'turn_off'],
			'scene.evening': ['activate']
		});
	});

	it('is undefined for nothing usable', () => {
		expect(parseActions(undefined)).toBeUndefined();
		expect(parseActions(['toggle'])).toBeUndefined();
		expect(parseActions({ a: ['bogus'] })).toBeUndefined();
	});

	it('keeps a __proto__ target as an own key', () => {
		const got = parseActions(JSON.parse('{"__proto__":["run"]}'));
		expect(got && Object.hasOwn(got, '__proto__')).toBe(true);
	});

	it('is read from GET /api/values entries', async () => {
		const got = await getValues(
			['a', 'b'],
			json({
				a: { value: { data: {} }, stale: false, error: null, actions: { 'switch.x': ['toggle'] } },
				b: { value: { data: {} }, stale: false, error: null }
			})
		);
		expect(got?.a.actions).toEqual({ 'switch.x': ['toggle'] });
		expect(got?.b).not.toHaveProperty('actions');
	});
});

describe('switchAction', () => {
	it('sends the explicit action for the shown state', () => {
		expect(switchAction(true)).toBe('turn_off');
		expect(switchAction(false)).toBe('turn_on');
		expect(switchAction(undefined)).toBe('toggle');
	});
});

describe('postCardAction', () => {
	it('posts the target and action and reads the new value', async () => {
		const fetcher = json({
			ok: true,
			result: {
				value: { data: { items: [] } },
				fetchedAt: '2026-12-07T10:00:00Z',
				stale: false,
				error: null,
				actions: { 'light.kitchen': ['turn_on'] }
			}
		});
		const got = await postCardAction('c 1', 'light.kitchen', 'turn_off', fetcher);
		expect(fetcher).toHaveBeenCalledWith('/api/cards/c%201/action', {
			method: 'POST',
			cache: 'no-store',
			headers: { 'Content-Type': 'application/json' },
			body: '{"target":"light.kitchen","action":"turn_off"}'
		});
		expect(got).toEqual({
			ok: true,
			result: {
				value: { data: { items: [] } },
				fetchedAt: '2026-12-07T10:00:00Z',
				stale: false,
				error: null,
				actions: { 'light.kitchen': ['turn_on'] }
			}
		});
	});

	it('is ok without a result', async () => {
		expect(await postCardAction('c', 't', 'run', json({ ok: true }))).toEqual({ ok: true });
	});

	it('reports upstream failures with their status', async () => {
		expect(
			await postCardAction(
				'c',
				't',
				'run',
				json({ ok: false, error: { code: 'upstream_status', status: 500 } })
			)
		).toEqual({ ok: false, code: 'upstream_status', status: 500 });
		expect(
			await postCardAction(
				'c',
				't',
				'run',
				json({ ok: false, error: { code: 'upstream_unauthorized' } })
			)
		).toEqual({ ok: false, code: 'upstream_unauthorized' });
	});

	it('reports refusals by code', async () => {
		expect(await postCardAction('c', 't', 'run', json({ error: 'rate_limited' }, 429))).toEqual({
			ok: false,
			code: 'rate_limited'
		});
		expect(
			await postCardAction('c', 't', 'run', json({ error: 'action_not_allowed' }, 403))
		).toEqual({ ok: false, code: 'action_not_allowed' });
		expect(await postCardAction('c', 't', 'run', json({ error: 'unauthenticated' }, 401))).toEqual({
			ok: false,
			code: 'unauthenticated'
		});
		expect(await postCardAction('c', 't', 'run', json('nope', 500))).toEqual({
			ok: false,
			code: 'unknown'
		});
		const offline = vi.fn().mockRejectedValue(new TypeError('offline'));
		expect(await postCardAction('c', 't', 'run', offline)).toEqual({ ok: false, code: 'unknown' });
	});
});

describe('needsConfirm', () => {
	it('is true for stop, restart and decline only, over the whole vocabulary', () => {
		for (const a of ACTION_NAMES) {
			expect(needsConfirm(a), a).toBe(a === 'stop' || a === 'restart' || a === 'decline');
		}
	});
});
