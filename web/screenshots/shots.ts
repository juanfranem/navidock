import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, seed, test } from '../e2e/helpers';
import {
	board,
	DESKTOP,
	fillSecrets,
	guard,
	idle,
	MOBILE,
	NOW,
	setLogin,
	settled,
	shoot,
	startEditing,
	TABLET,
	USER
} from './lib';

// The documentation screenshots (M9b, ADR 0054): one test per image in
// docs/images/ (or $NAVIDOCK_SHOTS_DIR). The board is seeded through the
// real API; every answer that would come from an upstream service is canned
// from fixtures/ (see lib.ts), and any other request that would leave the
// server's origin, or reach a server route that contacts upstreams, fails
// the run. Run with `npm run screenshots` after `npm run build`.

const THEMES = path.join(import.meta.dirname, '../../themes');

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

// One shot per ready-made theme in themes/: the demo board with that theme
// saved in it, as after importing the file.
for (const file of readdirSync(THEMES)
	.filter((f) => f.endsWith('.json'))
	.sort()) {
	const name = path.basename(file, '.json');

	test(`theme-${name}.png`, async ({ page, request, baseURL }) => {
		const theme = JSON.parse(readFileSync(path.join(THEMES, file), 'utf8')) as Record<
			string,
			unknown
		>;
		delete theme.navidockTheme;
		const doc = JSON.parse(board(new URL(baseURL!).origin)) as Record<string, unknown>;
		await seed(request, JSON.stringify({ ...doc, settings: { theme } }));
		await page.goto('/');
		await settled(page);
		await shoot(page, `theme-${name}.png`);
	});
}

test.describe('mobile', () => {
	test.use({ viewport: MOBILE, isMobile: true, hasTouch: true });

	test('mobile.png', async ({ page }) => {
		await page.goto('/');
		await settled(page);
		await shoot(page, 'mobile.png');
	});
});

test.describe('tablet', () => {
	test.use({ viewport: TABLET, hasTouch: true });

	test('tablet.png', async ({ page }) => {
		await page.goto('/');
		await settled(page);
		await shoot(page, 'tablet.png');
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
		await fillSecrets(request);
		const toolbar = await startEditing(page);
		await toolbar.getByRole('button', { name: 'Connections' }).click();
		const dlg = page.getByRole('dialog', { name: 'Connections' });
		await expect(dlg.getByTestId('connection')).toHaveCount(7);
		await idle(page);
		await shoot(page, 'connections.png');
	});

	test('theme-editor.png', async ({ page }) => {
		await page.goto('/settings/appearance');
		await expect(page.getByRole('heading', { level: 1, name: 'Appearance' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeVisible();
		await idle(page);
		await shoot(page, 'theme-editor.png');
	});

	test('settings.png', async ({ page }) => {
		await page.goto('/settings/general');
		await expect(page.getByRole('heading', { level: 1, name: 'General' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeVisible();
		await idle(page);
		await shoot(page, 'settings.png');
	});

	test('users-login.png', async ({ page }) => {
		const toolbar = await startEditing(page);
		await toolbar.getByRole('button', { name: 'Users & login' }).click();
		await expect(page.getByRole('dialog', { name: 'Users & login' })).toBeVisible();
		await idle(page);
		await shoot(page, 'users-login.png');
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
