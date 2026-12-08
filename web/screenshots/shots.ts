import { mkdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import type { APIRequestContext, BrowserContext, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, seed, test } from '../e2e/helpers';

// The documentation screenshots (M9b, ADR 0054): one test per image in
// docs/images/ (or $NAVIDOCK_SHOTS_DIR). The board is seeded through the
// real API; every answer that would come from an upstream service is canned
// here from fixtures/, and any other request that would leave the server's
// origin, or reach a server route that contacts upstreams, fails the run.
// Run with `npm run screenshots` after `npm run build`.

/** The fixed clock: fixture times are written relative to it (see `when`). */
const NOW = new Date('2026-12-07T10:00:00Z');
const FIXTURES = path.join(import.meta.dirname, 'fixtures');
const OUT = process.env.NAVIDOCK_SHOTS_DIR
	? path.resolve(process.env.NAVIDOCK_SHOTS_DIR)
	: path.join(import.meta.dirname, '../../docs/images');
const DESKTOP = { width: 1440, height: 900 };
const MOBILE = { width: 390, height: 844 };
/** The trusted-proxy user of the signed-in shots (see the config's env). */
const USER = { 'X-Test-User': 'admin' };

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

function json<T = Record<string, unknown>>(name: string): T {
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
async function guard(context: BrowserContext, origin: string): Promise<string[]> {
	const blocked: string[] = [];
	const values = json<Record<string, Record<string, unknown>>>('values.json');
	const status = json<Record<string, unknown>>('status.json');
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
	await context.route(on('/api/cards/hCam/image'), (route) =>
		route.fulfill({
			contentType: 'image/svg+xml',
			headers: { 'Cache-Control': 'no-store' },
			body: readFileSync(path.join(FIXTURES, 'camera.svg'))
		})
	);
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
function board(origin: string): string {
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
async function settled(page: Page) {
	const cards = page.getByTestId('integration');
	await expect(cards.first()).toBeVisible();
	await expect(page.getByTestId('integration-loading')).toHaveCount(0);
	await expect(page.getByTestId('integration-value')).toHaveCount(await cards.count());
	await expect(page.getByTestId('integration-error')).toHaveCount(0);
	await expect(page.locator('[data-testid="status"].unknown')).toHaveCount(0);
	await idle(page);
}

/** Fonts ready and every image in the viewport loaded. */
async function idle(page: Page) {
	await page.evaluate(() => document.fonts.ready.then(() => undefined));
	await page.waitForFunction(() =>
		[...document.images].every((img) => {
			const r = img.getBoundingClientRect();
			const visible = r.bottom > 0 && r.top < innerHeight && r.width > 0;
			return !visible || (img.complete && img.naturalWidth > 0);
		})
	);
}

async function shoot(page: Page, name: string, fullPage = false) {
	mkdirSync(OUT, { recursive: true });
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
	await page.screenshot({
		path: path.join(OUT, name),
		type: 'png',
		animations: 'disabled',
		caret: 'hide',
		fullPage
	});
}

async function startEditing(page: Page) {
	await page.goto('/');
	await settled(page);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await expect(toolbar).toBeVisible();
	return toolbar;
}

let blocked: string[] = [];

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	reducedMotion: 'reduce',
	viewport: DESKTOP,
	deviceScaleFactor: 1
});

test.beforeEach(async ({ page, context, request, baseURL }) => {
	const origin = new URL(baseURL!).origin;
	blocked = await guard(context, origin);
	await page.clock.setFixedTime(NOW);
	await seed(request, board(origin));
});

test.afterEach(() => {
	expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
});

test('dashboard-light.png', async ({ page }) => {
	await page.goto('/');
	await settled(page);
	await shoot(page, 'dashboard-light.png', true);
});

test.describe('dark', () => {
	test.use({ colorScheme: 'dark' });

	test('dashboard-dark.png', async ({ page }) => {
		await page.goto('/');
		await settled(page);
		await shoot(page, 'dashboard-dark.png', true);
	});
});

test.describe('mobile', () => {
	test.use({ viewport: MOBILE, isMobile: true, hasTouch: true });

	test('mobile.png', async ({ page }) => {
		await page.goto('/');
		await settled(page);
		await shoot(page, 'mobile.png');
	});
});

// The trusted-proxy header names a user only while login is on (M3d).
test.describe('signed in', () => {
	test.use({ extraHTTPHeaders: USER });
	test.beforeEach(({ request }) => setLogin(request, true));
	test.afterEach(({ request }) => setLogin(request, false));

	test('edit-mode.png', async ({ page }) => {
		await startEditing(page);
		await idle(page);
		await shoot(page, 'edit-mode.png');
	});

	test('add-card.png', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await expect(page.getByRole('dialog', { name: 'What kind of card?' })).toBeVisible();
		await idle(page);
		await shoot(page, 'add-card.png');
	});

	test('card-form.png', async ({ page }) => {
		await startEditing(page);
		await page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: now playing' }).click();
		await expect(
			page.getByRole('dialog', { name: 'Edit card: Jellyfin: now playing' })
		).toBeVisible();
		await idle(page);
		await shoot(page, 'card-form.png');
	});

	test('connections.png', async ({ page, request }) => {
		// Invented placeholder keys, stored only in this run's temp data dir,
		// so the list shows connections that are set up.
		const doc = json<{ connections: { id: string }[] }>('board.json');
		for (const { id } of doc.connections) {
			const res = await request.put(`/api/connections/${id}/secret`, {
				data: { value: `placeholder-${id}` }
			});
			if (!res.ok()) throw new Error(`secret for ${id}: ${res.status()}`);
		}
		const toolbar = await startEditing(page);
		await toolbar.getByRole('button', { name: 'Connections' }).click();
		const dlg = page.getByRole('dialog', { name: 'Connections' });
		await expect(dlg.getByTestId('connection')).toHaveCount(7);
		await idle(page);
		await shoot(page, 'connections.png');
	});

	test('theme-editor.png', async ({ page }) => {
		const toolbar = await startEditing(page);
		await toolbar.getByRole('button', { name: 'Theme' }).click();
		await expect(page.getByRole('dialog', { name: 'Theme' })).toBeVisible();
		await idle(page);
		await shoot(page, 'theme-editor.png');
	});

	test('plugin-preview.png', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Plugins', exact: true }).click();
		await page
			.getByRole('dialog', { name: 'Plugins' })
			.getByRole('button', { name: /Add plugin/ })
			.click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		await add.getByLabel('GitHub repository').fill('https://github.com/example/navidock-tides');
		await add.getByRole('button', { name: 'Review' }).click();
		await expect(add.getByTestId('plugin-preview')).toBeVisible();
		await add.getByLabel('GitHub repository').blur();
		await idle(page);
		await shoot(page, 'plugin-preview.png');
	});
});

/** Login on (or off) through the API; `request` keeps its own cookie. */
async function setLogin(request: APIRequestContext, enabled: boolean) {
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

test('login.png', async ({ page, request }) => {
	await setLogin(request, true);
	try {
		await page.goto('/');
		await expect(page).toHaveURL(/\/login/);
		await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
		await idle(page);
		await shoot(page, 'login.png');
	} finally {
		await setLogin(request, false);
	}
});
