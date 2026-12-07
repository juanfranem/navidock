import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, seed, test } from './helpers';

test.use({ locale: 'en-US' });

// The e2e data dir may already hold this user from an earlier run, so every
// test uses the same credentials and leaves login off (afterEach).
const USER = 'admin';
const PASSWORD = 'password1';

/** Turns login off through the API, signing in first if needed. */
async function loginOff(request: APIRequestContext) {
	const body = { enabled: false, guestView: false };
	let res = await request.put('/api/auth/settings', { data: body });
	if (res.status() === 401) {
		await request.post('/api/auth/login', { data: { username: USER, password: PASSWORD } });
		res = await request.put('/api/auth/settings', { data: body });
	}
	if (!res.ok()) throw new Error(`turning login off failed: ${res.status()}`);
}

/** Turns login on through the API with the page's cookie jar (signs it in). */
async function loginOn(page: Page, guestView: boolean) {
	const res = await page.request.put('/api/auth/settings', {
		data: { enabled: true, guestView, admin: { username: USER, password: PASSWORD } }
	});
	if (!res.ok()) throw new Error(`turning login on failed: ${res.status()} ${await res.text()}`);
}

async function openUserMenu(page: Page) {
	await page.getByLabel(`Account menu for ${USER}`).click();
}

test.beforeEach(async ({ request }) => {
	await loginOff(request);
	await seed(request, fixture('config.json'));
});

test.afterEach(async ({ page }) => {
	await loginOff(page.request);
});

test('turning login on from edit mode signs the owner in', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Users & login' }).click();
	const dlg = page.getByRole('dialog', { name: 'Users & login' });
	await dlg.getByLabel('Require sign-in').check();
	await dlg.getByLabel('Username').fill(USER);
	await dlg.getByLabel('Password', { exact: true }).fill(PASSWORD);
	const repeat = dlg.getByLabel('Repeat the new password');
	if (await repeat.isVisible()) {
		// First run: creating the admin checks the repeated password first.
		await repeat.fill('something-else');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg.getByText('The passwords do not match.')).toBeVisible();
		await dlg.getByLabel('Password', { exact: true }).fill(PASSWORD);
		await repeat.fill(PASSWORD);
	}
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toBeHidden();
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeVisible();

	// Another visitor (no cookie) may not even read the dashboard now.
	const anonymous = await page.context().browser()!.newContext();
	const res = await anonymous.request.get(new URL('/api/config', page.url()).href);
	expect(res.status()).toBe(401);
	await anonymous.close();
});

test('signed-out visitors go to the sign-in page and back', async ({ page }) => {
	await loginOn(page, false);
	await page.goto('/');
	await openUserMenu(page);
	await page.getByRole('button', { name: 'Sign out' }).click();
	await expect(page).toHaveURL(/\/login\?next=%2F/);

	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill('wrong-password');
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('alert')).toHaveText('Wrong username or password.');
	await expect(page.getByLabel('Username')).toHaveValue(USER);

	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect(page.getByRole('link', { name: /Jellyfin/ })).toBeVisible();
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeVisible();
});

test('a deep link survives signing in', async ({ page }) => {
	await loginOn(page, false);
	await page.context().clearCookies();
	await page.goto('/b/lab');
	await expect(page).toHaveURL(/\/login\?next=%2Fb%2Flab/);
	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/b\/lab$/);
});

test('too many attempts shows the wait', async ({ page }) => {
	await loginOn(page, false);
	await page.context().clearCookies();
	// Answered here: real failures would block this IP for the next tests.
	await page.route('**/api/auth/login', (route) =>
		route.fulfill({
			status: 429,
			headers: { 'Retry-After': '900', 'Content-Type': 'application/json' },
			body: '{"error":"too_many_attempts"}'
		})
	);
	await page.goto('/login');
	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page.getByRole('alert')).toHaveText('Too many attempts. Try again in 15 min.');
});

test('guests can view but not edit', async ({ page }) => {
	await loginOn(page, true);
	await page.context().clearCookies();
	await page.goto('/');
	await expect(page.getByRole('link', { name: /Jellyfin/ })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeHidden();
	await expect(page.getByRole('group', { name: 'Dashboard menu' })).toBeHidden();
	await page.getByRole('link', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/login\?next=%2F/);
});

test('change own password', async ({ page }) => {
	await loginOn(page, false);
	await page.goto('/');
	await openUserMenu(page);
	await page.getByRole('button', { name: 'Change password' }).click();
	const dlg = page.getByRole('dialog', { name: 'Change password' });
	await dlg.getByLabel('Current password').fill('not-the-password');
	await dlg.getByLabel('New password', { exact: true }).fill('password2');
	await dlg.getByLabel('Repeat the new password').fill('password3');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('The passwords do not match.')).toBeVisible();

	await dlg.getByLabel('Repeat the new password').fill('password2');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('The current password is wrong.')).toBeVisible();

	try {
		await dlg.getByLabel('Current password').fill(PASSWORD);
		await dlg.getByLabel('New password', { exact: true }).fill('password2');
		await dlg.getByLabel('Repeat the new password').fill('password2');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg).toBeHidden();
		await expect(page.getByText('Password changed.')).toBeVisible();
	} finally {
		// Put the shared test password back for the other tests, even on failure.
		await page.request.put(`/api/auth/users/${USER}/password`, {
			data: { current: 'password2', new: PASSWORD }
		});
	}
});

test('signing out with guest view on leaves a guest dashboard', async ({ page }) => {
	await loginOn(page, true);
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Users & login' })).toBeVisible();
	await openUserMenu(page);
	await page.getByRole('button', { name: 'Sign out' }).click();
	// The editor of the old session closes; the guest sees the dashboard.
	await expect(page.getByRole('button', { name: 'Users & login' })).toBeHidden();
	await expect(page.getByRole('link', { name: /Jellyfin/ })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeHidden();
});

test('turning login off and on again from the dialog keeps the users', async ({ page }) => {
	await loginOn(page, false);
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Users & login' }).click();
	let dlg = page.getByRole('dialog', { name: 'Users & login' });
	await dlg.getByLabel('Require sign-in').uncheck();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toBeHidden();
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeHidden();

	await page.getByRole('button', { name: 'Users & login' }).click();
	dlg = page.getByRole('dialog', { name: 'Users & login' });
	await dlg.getByLabel('Require sign-in').check();
	await expect(
		dlg.getByText('Sign in with an existing user to turn sign-in back on.')
	).toBeVisible();
	await expect(dlg.getByLabel('Repeat the new password')).toBeHidden();
	await dlg.getByLabel('Guests can view the dashboard').check();
	await dlg.getByLabel('Username').fill(USER);
	await dlg.getByLabel('Password', { exact: true }).fill(PASSWORD);
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toBeHidden();
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeVisible();
	const session: unknown = await (await page.request.get('/api/auth/session')).json();
	expect(session).toMatchObject({ enabled: true, guestView: true, user: { name: USER } });
});

test('a user named by the trusted proxy is signed in without a password', async ({ page }) => {
	await loginOn(page, false);
	await page.context().clearCookies();
	await page.setExtraHTTPHeaders({ 'X-Test-User': 'ana@example.com' });
	await page.goto('/');
	await expect(page.getByRole('link', { name: /Jellyfin/ })).toBeVisible();
	await expect(page.getByTestId('proxy-user')).toHaveText('ana@example.com');
	// Sign out and password live at the proxy, not here.
	await expect(page.getByRole('button', { name: 'Sign out' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Change password' })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
});
