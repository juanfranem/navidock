import type { APIRequestContext, Page } from '@playwright/test';
import { alerts, expect, fixture, openSettings, SCHEMA_VERSION, seed, test } from './helpers';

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

const panel = (page: Page) => page.locator('section.content');
const saveButton = (page: Page) => page.getByRole('button', { name: 'Save', exact: true });

test('turning login on from the settings page signs the owner in, without Save', async ({
	page
}) => {
	await openSettings(page, 'users');
	const dlg = panel(page);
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
	await expect(dlg.getByTestId('login-applied')).toHaveText('Saved.');
	await expect(page.getByTestId('toasts-ok')).toContainText('Saved.');
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeVisible();
	await expect(page).toHaveURL(/\/settings\/users$/);
	await expect(dlg.getByTestId('saved-at-once')).toBeVisible();
	await expect(saveButton(page)).toBeDisabled();

	// Another visitor (no cookie) may not even read the dashboard now.
	const anonymous = await page.context().browser()!.newContext();
	const res = await anonymous.request.get(new URL('/api/config', page.url()).href);
	expect(res.status()).toBe(401);
	await anonymous.close();

	// Off and on again without a reload: the administrator now exists.
	await dlg.getByLabel('Require sign-in').uncheck();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByTestId('login-applied')).toHaveText('Saved.');
	await dlg.getByLabel('Require sign-in').check();
	await expect(repeat).toBeHidden();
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
	await expect(alerts(page)).toHaveText('Wrong username or password.');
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

test('a private embedded page loads after signing in without a reload (ADR 0084)', async ({
	page
}) => {
	await seed(
		page.request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'b1',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 's1',
							title: 'Widgets',
							span: 4,
							cards: [
								{
									id: 'c1',
									type: 'embed',
									w: 2,
									h: 2,
									options: { url: 'http://embed.test/private' }
								}
							]
						}
					]
				}
			]
		})
	);
	await page.route('http://embed.test/**', (route) =>
		route.fulfill({ contentType: 'text/html', body: '<!doctype html><p id="hi">Private hello</p>' })
	);
	await loginOn(page, false);
	await page.context().clearCookies();
	// The page is served before sign-in, so its policy frames nothing.
	await page.goto('/');
	await expect(page).toHaveURL(/\/login/);
	await page.getByLabel('Username').fill(USER);
	await page.getByLabel('Password').fill(PASSWORD);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect(page.frameLocator('[data-testid="embed"] iframe').locator('#hi')).toHaveText(
		'Private hello'
	);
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
	await expect(alerts(page)).toHaveText('Too many attempts. Try again in 15 min.');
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
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await expect(toolbar.getByRole('link', { name: 'Settings', exact: true })).toBeVisible();
	await openUserMenu(page);
	await page.getByRole('button', { name: 'Sign out' }).click();
	// The editor of the old session closes; the guest sees the dashboard.
	await expect(toolbar).toBeHidden();
	await expect(page.getByRole('link', { name: 'Settings', exact: true })).toBeHidden();
	await expect(page.getByRole('link', { name: /Jellyfin/ })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeHidden();
});

test('turning login off and on again from the page keeps the users', async ({ page }) => {
	await loginOn(page, false);
	await openSettings(page, 'users');
	const dlg = panel(page);
	await dlg.getByLabel('Require sign-in').uncheck();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByTestId('login-applied')).toHaveText('Saved.');
	await expect(page.getByLabel(`Account menu for ${USER}`)).toBeHidden();

	await dlg.getByLabel('Require sign-in').check();
	await expect(
		dlg.getByText('Sign in with an existing user to turn sign-in back on.')
	).toBeVisible();
	await expect(dlg.getByLabel('Repeat the new password')).toBeHidden();
	await dlg.getByLabel('Guests can view the dashboard').check();
	await dlg.getByLabel('Username').fill(USER);
	await dlg.getByLabel('Password', { exact: true }).fill(PASSWORD);
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByTestId('login-applied')).toHaveText('Saved.');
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

/** A second user for the M3c tests; removed first in case a run was cut short. */
async function freshBob(page: Page) {
	await page.request.delete('/api/auth/users/bob');
	const res = await page.request.post('/api/auth/users', {
		data: { username: 'bob', password: 'password2' }
	});
	if (!res.ok()) throw new Error(`adding bob failed: ${res.status()}`);
}

async function openUsers(page: Page) {
	await openSettings(page, 'users');
	return panel(page);
}

test('signed-in users add, reset and remove users', async ({ page, browser }) => {
	await loginOn(page, false);
	await page.request.delete('/api/auth/users/bob');
	const dlg = await openUsers(page);
	await expect(dlg.getByRole('listitem')).toHaveText([`${USER} (you)`]);
	// The only user cannot be removed, and your own password is changed from the account menu.
	await expect(dlg.getByRole('button', { name: `Remove ${USER}` })).toHaveCount(0);
	await expect(dlg.getByRole('button', { name: `New password for ${USER}` })).toHaveCount(0);

	await dlg.getByRole('button', { name: 'Add user' }).click();
	const add = page.getByRole('dialog', { name: 'Add user' });
	await add.getByLabel('Username').fill('Bob');
	await add.getByLabel('Password', { exact: true }).fill('short');
	await add.getByLabel('Repeat the new password').fill('short');
	await add.getByRole('button', { name: 'Apply' }).click();
	await expect(add.getByText('Use at least 8 characters.')).toBeVisible();
	await add.getByLabel('Password', { exact: true }).fill('password2');
	await add.getByLabel('Repeat the new password').fill('password2');
	await add.getByRole('button', { name: 'Apply' }).click();
	await expect(add).toBeHidden();
	await expect(dlg.getByRole('status')).toHaveText('User "bob" added.');
	await expect(page.getByTestId('toasts-ok')).toContainText('User "bob" added.');
	await expect(dlg.getByRole('listitem')).toHaveCount(2);
	await expect(dlg.getByRole('listitem').nth(1)).toContainText('bob');
	await expect(dlg.getByRole('button', { name: `Remove ${USER}` })).toBeVisible();

	await dlg.getByRole('button', { name: 'Add user' }).click();
	await add.getByLabel('Username').fill('bob');
	await add.getByLabel('Password', { exact: true }).fill('password2');
	await add.getByLabel('Repeat the new password').fill('password2');
	await add.getByRole('button', { name: 'Apply' }).click();
	await expect(add.getByText('That username is already taken.')).toBeVisible();
	await add.getByRole('button', { name: 'Cancel' }).click();
	await expect(dlg).toBeVisible();

	// Bob signs in elsewhere; a reset ends that session and replaces the password.
	const other = await browser.newContext({ baseURL: test.info().project.use.baseURL });
	const signIn = (password: string) =>
		other.request.post('/api/auth/login', { data: { username: 'bob', password } });
	expect((await signIn('password2')).status()).toBe(204);
	await dlg.getByRole('button', { name: 'New password for bob' }).click();
	const reset = page.getByRole('dialog', { name: 'New password for bob' });
	await reset.getByLabel('New password', { exact: true }).fill('password3');
	await reset.getByLabel('Repeat the new password').fill('password3');
	await reset.getByRole('button', { name: 'Apply' }).click();
	await expect(reset).toBeHidden();
	await expect(dlg.getByRole('status')).toHaveText('New password set for "bob".');
	expect((await other.request.get('/api/auth/users')).status()).toBe(401);
	expect((await signIn('password2')).status()).toBe(401);
	expect((await signIn('password3')).status()).toBe(204);
	await other.close();

	page.once('dialog', (d) => void d.accept());
	await dlg.getByRole('button', { name: 'Remove bob' }).click();
	await expect(dlg.getByRole('status')).toHaveText('User "bob" removed.');
	await expect(page.getByTestId('toasts-ok')).toContainText('User "bob" removed.');
	await expect(dlg.getByRole('listitem')).toHaveText([`${USER} (you)`]);
});

test('a change to users or login that fails shows an error toast', async ({ page }) => {
	await loginOn(page, false);
	await freshBob(page);
	const dlg = await openUsers(page);
	await page.route('/api/auth/users/bob', (route) =>
		route.request().method() === 'DELETE'
			? route.fulfill({ status: 500, json: { error: 'boom' } })
			: route.fallback()
	);
	page.once('dialog', (d) => void d.accept());
	await dlg.getByRole('button', { name: 'Remove bob' }).click();
	await expect(dlg.getByRole('alert')).toBeVisible();
	await expect(page.getByTestId('toasts-error')).toContainText('Something went wrong. Try again.');
	await expect(page.getByTestId('toasts-ok')).toBeEmpty();
	await page.unroute('/api/auth/users/bob');

	await page.route('/api/auth/settings', (route) =>
		route.request().method() === 'PUT'
			? route.fulfill({ status: 500, json: { error: 'boom' } })
			: route.fallback()
	);
	await dlg.getByLabel('Guests can view the dashboard').check();
	await page.getByTestId('toasts-error').getByRole('button').click();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(page.getByTestId('toasts-error')).toContainText('Something went wrong. Try again.');
	await page.request.delete('/api/auth/users/bob');
});

test('removing your own user signs you out', async ({ page, browser }) => {
	await loginOn(page, false);
	await freshBob(page);
	const ctx = await browser.newContext({
		baseURL: test.info().project.use.baseURL,
		locale: 'en-US'
	});
	const bob = await ctx.newPage();
	await bob.request.post('/api/auth/login', { data: { username: 'bob', password: 'password2' } });
	const dlg = await openUsers(bob);
	await expect(dlg.getByRole('listitem').filter({ hasText: 'bob (you)' })).toBeVisible();
	bob.once('dialog', (d) => {
		expect(d.message()).toBe('Remove your own user "bob"? You will be signed out.');
		void d.accept();
	});
	await dlg.getByRole('button', { name: 'Remove bob' }).click();
	await expect(bob).toHaveURL(/\/login/);
	await ctx.close();
});

test('the users list shows single sign-on links and removes them', async ({ page }) => {
	await loginOn(page, false);
	await freshBob(page);
	// Linking needs a provider, which e2e has none of: the list is mocked.
	let bobLinked = true;
	await page.route('/api/auth/users', (route) =>
		route.request().method() === 'GET'
			? route.fulfill({
					json: {
						users: [
							{ name: USER, linked: true },
							{ name: 'bob', linked: bobLinked }
						]
					}
				})
			: route.fallback()
	);
	let deleted = 0;
	await page.route('/api/auth/users/bob/oidc', (route) => {
		deleted++;
		bobLinked = false;
		return route.fulfill({ status: 204 });
	});
	const dlg = await openUsers(page);
	const bob = dlg.getByRole('listitem').nth(1);
	await expect(bob).toContainText('single sign-on linked');
	await expect(dlg.getByRole('listitem').first()).toContainText('single sign-on linked');
	// Your own link is removed from the account menu.
	await expect(dlg.getByRole('button', { name: `Unlink single sign-on for ${USER}` })).toHaveCount(
		0
	);

	page.once('dialog', (d) => void d.dismiss());
	await dlg.getByRole('button', { name: 'Unlink single sign-on for bob' }).click();
	expect(deleted).toBe(0);
	page.once('dialog', (d) => {
		expect(d.message()).toContain('signed out everywhere');
		void d.accept();
	});
	await dlg.getByRole('button', { name: 'Unlink single sign-on for bob' }).click();
	await expect(dlg.getByRole('status')).toHaveText('Single sign-on unlinked for bob.');
	expect(deleted).toBe(1);
	await expect(bob).not.toContainText('single sign-on linked');
	await page.request.delete('/api/auth/users/bob');
});
