import { existsSync, mkdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import type { APIRequestContext, BrowserContext, Locator, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION } from '../e2e/helpers';

// Shared by the documentation screenshots (shots.ts) and the demo recordings
// (demos.ts): the demo board, the canned upstream answers and the waits that
// tell when the page is fully drawn (M9b, ADR 0054; ADR 0056).

/** The fixed clock: fixture times are written relative to it (see `when`). */
export const NOW = new Date('2026-12-07T10:00:00Z');
const FIXTURES = path.join(import.meta.dirname, 'fixtures');
/** Where the images go: docs/images, or $NAVIDOCK_SHOTS_DIR. */
export const OUT = process.env.NAVIDOCK_SHOTS_DIR
	? path.resolve(process.env.NAVIDOCK_SHOTS_DIR)
	: path.join(import.meta.dirname, '../../docs/images');
export const DESKTOP = { width: 1440, height: 900 };
export const TABLET = { width: 820, height: 1180 };
export const MOBILE = { width: 390, height: 844 };
/** The trusted-proxy user of the signed-in shots (see the config's env). */
export const USER = { 'X-Test-User': 'admin' };

const UNIT_MS = { m: 60_000, h: 3_600_000, d: 86_400_000 } as const;

/**
 * A fixture time: "@now", "@now-25m", "@now+2d" (RFC 3339) or "@day+1"
 * (a date), counted from NOW. Other strings are returned as they are.
 */
function when(s: string): string {
	const m = /^@(now|day)(?:([+-]\d+)([mhd])?)?$/.exec(s);
	if (!m) return s;
	const unit = (m[3] ?? 'd') as keyof typeof UNIT_MS;
	const t = new Date(NOW.getTime() + Number(m[2] ?? 0) * UNIT_MS[unit]);
	return m[1] === 'day' ? t.toISOString().slice(0, 10) : t.toISOString().replace('.000', '');
}

function resolveTimes(v: unknown): unknown {
	if (typeof v === 'string') return when(v);
	if (Array.isArray(v)) return v.map(resolveTimes);
	if (v && typeof v === 'object') {
		return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, resolveTimes(x)]));
	}
	return v;
}

export function json<T = Record<string, unknown>>(name: string): T {
	return resolveTimes(JSON.parse(readFileSync(path.join(FIXTURES, name), 'utf8'))) as T;
}

// Server routes that fetch from upstream services (AC2). The first four are
// answered from fixtures; any of them reaching the server fails the run.
const UPSTREAM_ROUTES = [
	/^\/api\/values$/,
	/^\/api\/status$/,
	/^\/api\/cards\/[^/]+\/image$/,
	/^\/api\/cards\/[^/]+\/action$/,
	/^\/api\/plugins(\/.*)?$/,
	/^\/api\/connections\/[^/]+\/test$/,
	/^\/api\/theme\/import$/
];

/**
 * Routes every request of the context: canned answers for the upstream
 * routes, the server's origin for the rest, nothing anywhere else. Returns
 * the list of blocked requests, which must stay empty.
 */
export async function guard(
	context: BrowserContext,
	origin: string,
	canned: {
		values?: Record<string, Record<string, unknown>>;
		status?: Record<string, unknown>;
	} = {}
): Promise<string[]> {
	const blocked: string[] = [];
	const values = canned.values ?? json<Record<string, Record<string, unknown>>>('values.json');
	const status = canned.status ?? json<Record<string, unknown>>('status.json');
	const fetchedAt = NOW.toISOString().replace('.000', '');
	/** Matches the server's own URLs with this path. */
	const on = (p: string | RegExp) => (url: URL) =>
		url.origin === origin && (typeof p === 'string' ? url.pathname === p : p.test(url.pathname));

	// Registered first, so it runs only when no canned route below matched.
	await context.route('**/*', (route) => {
		const url = new URL(route.request().url());
		if (url.origin === origin && !UPSTREAM_ROUTES.some((r) => r.test(url.pathname))) {
			return route.continue();
		}
		blocked.push(`${route.request().method()} ${url.href}`);
		return route.abort('blockedbyclient');
	});
	await context.route(on('/api/values'), (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		const body = Object.fromEntries(
			ids
				.filter((id) => Object.hasOwn(values, id))
				.map((id) => [id, { fetchedAt, stale: false, error: null, ...values[id] }])
		);
		return route.fulfill({ json: body });
	});
	await context.route(on('/api/status'), (route) => {
		const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
		return route.fulfill({
			json: Object.fromEntries(
				ids.filter((id) => Object.hasOwn(status, id)).map((id) => [id, status[id]])
			)
		});
	});
	// A cover target names a drawing in fixtures/covers (M12a); any other
	// target gets the camera view.
	await context.route(on(/^\/api\/cards\/[^/]+\/image$/), (route) => {
		const target = new URL(route.request().url()).searchParams.get('target') ?? '';
		const cover = path.join(FIXTURES, 'covers', `${path.basename(target)}.svg`);
		return route.fulfill({
			contentType: 'image/svg+xml',
			headers: { 'Cache-Control': 'no-store' },
			body: readFileSync(existsSync(cover) ? cover : path.join(FIXTURES, 'camera.svg'))
		});
	});
	// News thumbnails (M13d1): the example image host is answered from the
	// fixtures, so nothing leaves the machine.
	await context.route(/^https:\/\/images\.example\.com\/news\/[a-z-]+\.svg$/, (route) => {
		const name = path.basename(new URL(route.request().url()).pathname);
		return route.fulfill({
			contentType: 'image/svg+xml',
			body: readFileSync(path.join(FIXTURES, 'pictures', name))
		});
	});
	await context.route(on(/^\/shots-icons\/[a-z]+\.svg$/), (route) => {
		const name = path.basename(new URL(route.request().url()).pathname);
		return route.fulfill({
			contentType: 'image/svg+xml',
			body: readFileSync(path.join(FIXTURES, 'icons', name))
		});
	});
	await context.route(on('/api/plugins'), (route) =>
		route.request().method() === 'GET'
			? route.fulfill({ json: json<unknown>('plugins.json') })
			: route.fallback()
	);
	await context.route(on('/api/plugins/preview'), (route) =>
		route.fulfill({ json: json<unknown>('plugin-preview.json') })
	);
	return blocked;
}

/** The demo board, with the schema version and icon URLs of this run. */
export function board(origin: string): string {
	return JSON.stringify(json('board.json'), (k, v: unknown) => {
		if (k === 'version') return SCHEMA_VERSION;
		if (typeof v === 'string' && v.startsWith('ICON:'))
			return `${origin}/shots-icons/${v.slice(5)}.svg`;
		return v;
	});
}

/**
 * Waits until the board is fully drawn: every integration card shows its
 * value, every status dot its state, every visible image has loaded.
 */
export async function settled(page: Page) {
	const cards = page.getByTestId('integration');
	await expect(cards.first()).toBeVisible();
	await expect(page.getByTestId('integration-loading')).toHaveCount(0);
	await expect(page.getByTestId('integration-value')).toHaveCount(await cards.count());
	await expect(page.getByTestId('integration-error')).toHaveCount(0);
	await expect(page.locator('[data-testid="status"].unknown')).toHaveCount(0);
	await idle(page);
}

/** Fonts ready and every image in the viewport loaded. */
export async function idle(page: Page) {
	await page.evaluate(() => document.fonts.ready.then(() => undefined));
	await page.waitForFunction(() =>
		[...document.images].every((img) => {
			const r = img.getBoundingClientRect();
			const visible = r.bottom > 0 && r.top < innerHeight && r.width > 0;
			return !visible || (img.complete && img.naturalWidth > 0);
		})
	);
}

/** Pointer away, hover transitions finished, two frames painted. */
async function quiet(page: Page) {
	await page.mouse.move(0, 0);
	// The pointer left whatever it clicked last (a hover transition starts
	// on the next frame): let those transitions finish, then paint twice.
	await page.evaluate(async () => {
		const frames = async () => {
			for (let i = 0; i < 2; i++) await new Promise((r) => requestAnimationFrame(r));
		};
		await frames();
		await Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined)));
		await frames();
	});
}

export async function shoot(page: Page, name: string, fullPage = false) {
	// `name` may hold a sub-directory.
	mkdirSync(path.dirname(path.join(OUT, name)), { recursive: true });
	await quiet(page);
	await page.screenshot({
		path: path.join(OUT, name),
		type: 'png',
		animations: 'disabled',
		caret: 'hide',
		fullPage
	});
}

/** One element, as `shoot` does the page; `name` may hold a sub-directory. */
export async function shootElement(page: Page, element: Locator, name: string) {
	mkdirSync(path.dirname(path.join(OUT, name)), { recursive: true });
	await quiet(page);
	await element.screenshot({
		path: path.join(OUT, name),
		type: 'png',
		animations: 'disabled',
		caret: 'hide'
	});
}

export async function startEditing(page: Page) {
	await page.goto('/');
	await settled(page);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await expect(toolbar).toBeVisible();
	return toolbar;
}

/** Login on (or off) through the API; `request` keeps its own cookie. */
export async function setLogin(request: APIRequestContext, enabled: boolean) {
	const res = await request.put('/api/auth/settings', {
		data: enabled
			? {
					enabled: true,
					guestView: false,
					admin: { username: 'admin', password: 'screenshots-only-1' }
				}
			: { enabled: false, guestView: false }
	});
	if (!res.ok()) throw new Error(`login ${enabled ? 'on' : 'off'}: ${res.status()}`);
}

/**
 * Invented placeholder keys for every connection of the demo board, stored
 * only in this run's temp data dir, so they show as set up.
 */
export async function fillSecrets(request: APIRequestContext) {
	const doc = json<{ connections: { id: string }[] }>('board.json');
	for (const { id } of doc.connections) {
		const res = await request.put(`/api/connections/${id}/secret`, {
			data: { value: `placeholder-${id}` }
		});
		if (!res.ok()) throw new Error(`secret for ${id}: ${res.status()}`);
	}
}
