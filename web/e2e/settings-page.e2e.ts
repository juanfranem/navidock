import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, openSettings, seed, test } from './helpers';

test.use({ locale: 'en-US' });

const USER = 'admin';
const PASSWORD = 'password1';
const LIGHT_BG = 'rgb(246, 247, 249)'; // #f6f7f9
const RED = 'rgb(255, 0, 0)';

const bodyBg = (page: Page) =>
	page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor);
const saveButton = (page: Page) => page.getByRole('button', { name: 'Save', exact: true });
const menu = (page: Page) => page.getByRole('navigation', { name: 'Settings sections' });

async function loginOff(request: APIRequestContext) {
	const body = { enabled: false, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', { data: body });
	}
	if (!res.ok()) throw new Error(`turning login off failed: ${res.status()}`);
}

test.beforeEach(async ({ request }) => {
	await loginOff(request);
	await seed(request, fixture('config.json'));
});

test.afterEach(async ({ page }) => {
	await loginOff(page.request);
});

test('the sections show their panel and the menu marks the current one', async ({ page }) => {
	for (const [path, heading] of [
		['/settings', 'General'],
		['/settings/nope', 'General'],
		['/settings/general', 'General'],
		['/settings/appearance', 'Appearance'],
		['/settings/css', 'CSS']
	] as const) {
		await page.goto(path);
		await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible();
		await expect(menu(page).locator('[aria-current="page"]')).toHaveText(heading);
		await expect(menu(page).locator('[aria-current="page"]')).toHaveCount(1);
	}

	// Under 40rem the menu is a row of tabs.
	await page.setViewportSize({ width: 480, height: 800 });
	const items = menu(page).getByRole('listitem');
	const a = await items.nth(0).boundingBox();
	const b = await items.nth(1).boundingBox();
	expect(b!.x).toBeGreaterThan(a!.x);
	expect(b!.y).toBe(a!.y);
});

test('the header shows Settings when it shows Edit', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeEnabled();
	await page.getByRole('link', { name: 'Settings', exact: true }).click();
	await expect(page).toHaveURL(/\/settings\/general$/);
	await expect(page.getByRole('heading', { level: 1, name: 'General' })).toBeVisible();
});

test('without a session the settings ask for sign-in and come back', async ({ page }) => {
	await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: false, admin: { username: USER, password: PASSWORD } }
	});
	await page.context().clearCookies();
	await page.goto('/settings/appearance');
	await expect(page).toHaveURL(/\/login\?next=%2Fsettings%2Fappearance/);
	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/settings\/appearance$/);
	await expect(page.getByRole('heading', { level: 1, name: 'Appearance' })).toBeVisible();
	await expect(saveButton(page)).toBeVisible();
});

test('a guest on the guest view is sent home and no editor starts', async ({ page }) => {
	await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	await page.context().clearCookies();
	await page.goto('/settings/general');
	await expect(page).toHaveURL(/\/$/);
	await expect(page.getByRole('link', { name: 'Settings', exact: true })).toHaveCount(0);
	await expect(saveButton(page)).toHaveCount(0);
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
});

test('opening a section starts the editor; Save waits for a change', async ({ page }) => {
	await openSettings(page, 'general');
	await expect(saveButton(page)).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Cancel', exact: true })).toBeEnabled();
	await page.getByLabel('Load icons from other sites').uncheck();
	await expect(saveButton(page)).toBeEnabled();
});

test('a theme colour repaints at once, saves and cancels', async ({ page, request }) => {
	await page.emulateMedia({ colorScheme: 'light' });
	await openSettings(page, 'appearance');
	const bg = page
		.getByRole('group', { name: 'Light colours' })
		.getByLabel('Background', { exact: true });

	// Cancel asks to discard a changed draft and puts the saved theme back.
	await bg.fill('#ff0000');
	await expect.poll(() => bodyBg(page)).toBe(RED);
	await expect(saveButton(page)).toBeEnabled();
	page.once('dialog', (d) => void d.accept());
	await page.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);

	// Save stores it and stays on the page; a reload shows it.
	await openSettings(page, 'appearance');
	await bg.fill('#ff0000');
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();
	await expect(page).toHaveURL(/\/settings\/appearance$/);
	const doc = (await (await request.get('/api/config')).json()) as { settings?: unknown };
	expect(doc.settings).toEqual({ theme: { light: { bg: '#ff0000' } } });
	await page.reload();
	await expect.poll(() => bodyBg(page)).toBe(RED);
});

const toolbar = (page: Page) => page.getByRole('toolbar', { name: 'Edit mode' });
const boardsNav = (page: Page) => page.getByRole('navigation', { name: 'Boards' });

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(toolbar(page)).toBeVisible();
}

test('a draft from edit mode survives a visit to Settings and is saved with it', async ({
	page,
	request
}) => {
	await startEditing(page);
	await page.getByRole('button', { name: 'Move board right' }).click();
	await toolbar(page).getByRole('link', { name: 'Settings' }).click();
	await expect(page).toHaveURL(/\/settings\/general$/);
	await expect(saveButton(page)).toBeEnabled();
	await page.getByLabel('Load icons from other sites').uncheck();

	// Back to the board (the draft is kept), then Save from the settings page.
	await page.goBack();
	await expect(toolbar(page)).toBeVisible();
	await toolbar(page).getByRole('link', { name: 'Settings' }).click();
	await expect(page.getByLabel('Load icons from other sites')).not.toBeChecked();
	await saveButton(page).click();
	await expect(saveButton(page)).toBeDisabled();
	const doc = (await (await request.get('/api/config')).json()) as {
		boards: { slug: string }[];
		settings?: { blockRemoteIcons?: boolean };
	};
	expect(doc.boards.map((b) => b.slug)).toEqual(['lab', 'home']);
	expect(doc.settings?.blockRemoteIcons).toBe(true);
});

test('a setting changed on Settings is saved from the board toolbar with the board edit', async ({
	page,
	request
}) => {
	await startEditing(page);
	await toolbar(page).getByRole('link', { name: 'Settings' }).click();
	await page.getByLabel('Load icons from other sites').uncheck();
	await page.goBack();
	await expect(toolbar(page)).toBeVisible();
	await page.getByRole('button', { name: 'Move board right' }).click();
	// Saving a changed icons setting reloads the page (AC9).
	await saveButton(page).click();
	await expect
		.poll(async () => {
			const c = (await (await request.get('/api/config')).json()) as {
				settings?: { blockRemoteIcons?: boolean };
			};
			return c.settings?.blockRemoteIcons;
		})
		.toBe(true);
	const doc = (await (await request.get('/api/config')).json()) as {
		boards: { slug: string }[];
		settings?: { blockRemoteIcons?: boolean };
	};
	expect(doc.boards.map((b) => b.slug)).toEqual(['lab', 'home']);
	expect(doc.settings?.blockRemoteIcons).toBe(true);
});

test('the edit toolbar no longer has the settings, theme and CSS buttons', async ({ page }) => {
	await startEditing(page);
	for (const name of ['Dashboard settings', 'Theme', 'Custom CSS']) {
		await expect(toolbar(page).getByRole('button', { name })).toHaveCount(0);
	}
});

test('export and import wait for unsaved changes', async ({ page }) => {
	await openSettings(page, 'general');
	const exportBtn = page.getByRole('button', { name: 'Export config' });
	const importBtn = page.getByRole('button', { name: 'Import config' });
	await expect(page.getByTestId('backup-dirty')).toHaveCount(0);
	await expect(exportBtn).toBeEnabled();
	await page.getByLabel('Load icons from other sites').uncheck();
	await expect(page.getByTestId('backup-dirty')).toHaveText(
		'Export and import use the saved dashboard; save or cancel your changes first.'
	);
	await expect(exportBtn).toBeDisabled();
	await expect(importBtn).toBeDisabled();
});

test('leaving the settings clean leaves edit mode; with changes it stays', async ({ page }) => {
	await openSettings(page, 'general');
	await boardsNav(page).getByRole('link', { name: 'Lab' }).click();
	await expect(page).toHaveURL(/\/b\/lab/);
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
	await expect(toolbar(page)).toHaveCount(0);

	await openSettings(page, 'general');
	await page.getByLabel('Load icons from other sites').uncheck();
	await boardsNav(page).getByRole('link', { name: 'Lab' }).click();
	await expect(page).toHaveURL(/\/b\/lab/);
	await expect(toolbar(page)).toBeVisible();
	await expect(saveButton(page)).toBeEnabled();
});

test('a rejected save is listed on the settings page', async ({ page }) => {
	await openSettings(page, 'css');
	await page.getByLabel('CSS', { exact: true }).fill('x'.repeat(64 * 1024 + 1));
	await saveButton(page).click();
	await expect(page.getByTestId('save-problems')).toBeVisible();
	await expect(page).toHaveURL(/\/settings\/css$/);
	await expect(saveButton(page)).toBeEnabled();
});

test('a stale copy offers overwrite and reload on the settings page', async ({ page, request }) => {
	await openSettings(page, 'general');
	await page.getByLabel('Load icons from other sites').uncheck();
	await seed(request, fixture('config.json').replace('"Lab"', '"Other lab"'));
	await saveButton(page).click();
	const dlg = page.getByRole('alertdialog', { name: 'Someone else changed the dashboard' });
	await expect(dlg).toBeVisible();
	await dlg.getByRole('button', { name: 'Overwrite' }).click();
	await expect(saveButton(page)).toBeDisabled();
	const doc = (await (await request.get('/api/config')).json()) as {
		settings?: { blockRemoteIcons?: boolean };
	};
	expect(doc.settings?.blockRemoteIcons).toBe(true);
});

const content = (page: Page) => page.locator('section.content');
const withConnection = () =>
	JSON.stringify({
		...(JSON.parse(fixture('config.json')) as object),
		connections: [
			{
				id: 'k1',
				integration: 'sonarr',
				name: 'Home Sonarr',
				options: { url: 'http://sonarr.lan' }
			}
		]
	});

test('Plugins and Connections show General when the visitor has no such section', async ({
	page
}) => {
	// Login is off, so there is no signed-in user: no Plugins (AC2).
	await page.goto('/settings/plugins');
	await expect(page.getByRole('heading', { level: 1, name: 'General' })).toBeVisible();
	await expect(menu(page).getByRole('link', { name: 'Plugins' })).toHaveCount(0);
	await expect(menu(page).getByRole('link', { name: 'Users and login' })).toBeVisible();
	await expect(menu(page).getByRole('link', { name: 'Connections' })).toBeVisible();

	// No integration that has a connection: no Connections.
	await page.route('**/api/integrations', (route) =>
		route.fulfill({ json: { contract: 1, integrations: [] } })
	);
	await page.goto('/settings/connections');
	await expect(page.getByRole('heading', { level: 1, name: 'General' })).toBeVisible();
	await expect(menu(page).getByRole('link', { name: 'Connections' })).toHaveCount(0);
});

test('?open=<id> opens that connection of the draft; an unknown id opens nothing', async ({
	page,
	request
}) => {
	await seed(request, withConnection());
	await page.goto('/settings/connections?open=k1');
	await expect(page.getByRole('dialog', { name: 'Edit connection' })).toBeVisible();
	await expect(page.getByRole('heading', { level: 1, name: 'Connections' })).toBeVisible();
	// The parameter is spent: a reload does not open the form again.
	await expect(page).toHaveURL(/\/settings\/connections$/);

	await page.goto('/settings/connections?open=nope');
	await expect(content(page).getByTestId('service-tile').first()).toContainText('1 connection');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(saveButton(page)).toBeDisabled();
});

test('editing a connection enables Save; Users and login and Plugins do not need it', async ({
	page,
	request
}) => {
	await seed(request, withConnection());
	await openSettings(page, 'connections');
	await expect(saveButton(page)).toBeDisabled();
	await content(page).getByTestId('service-tile').filter({ hasText: 'Sonarr' }).first().click();
	await page.getByRole('button', { name: 'Edit Home Sonarr' }).click();
	const form = page.getByRole('dialog', { name: 'Edit connection' });
	await form.getByLabel('Name', { exact: true }).fill('Renamed');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(saveButton(page)).toBeEnabled();

	await menu(page).getByRole('link', { name: 'Users and login' }).click();
	await expect(content(page).getByTestId('saved-at-once')).toBeVisible();
	await expect(saveButton(page)).toBeEnabled();
});

test('signing out on the settings page closes the editor and leaves the page', async ({ page }) => {
	await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: true, admin: { username: USER, password: PASSWORD } }
	});
	await page.goto('/settings/users');
	await expect(saveButton(page)).toBeVisible();
	await page.getByLabel(`Account menu for ${USER}`).click();
	await page.getByRole('button', { name: 'Sign out' }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect(saveButton(page)).toHaveCount(0);
	await expect(toolbar(page)).toHaveCount(0);
});

test('signing out without a guest view asks to sign in, and comes back', async ({ page }) => {
	await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView: false, admin: { username: USER, password: PASSWORD } }
	});
	await page.goto('/settings/users');
	await expect(saveButton(page)).toBeVisible();
	await page.getByLabel(`Account menu for ${USER}`).click();
	await page.getByRole('button', { name: 'Sign out' }).click();
	await expect(page).toHaveURL(/\/login\?next=%2Fsettings%2Fusers/);
	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/settings\/users$/);
	await expect(page.getByRole('heading', { level: 1, name: 'Users and login' })).toBeVisible();
	await expect(menu(page).getByRole('link', { name: 'Plugins' })).toBeVisible();
});
