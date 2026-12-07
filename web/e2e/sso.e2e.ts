import type { Page } from '@playwright/test';
import { expect, test } from './helpers';

test.use({ locale: 'en-US' });

// Single sign-on is configured on the host (M3e1), which these tests cannot
// do: the session answer is mocked, as the login page only reads it.
async function signedOut(page: Page, sso: { name: string } | null) {
	await page.route('/api/auth/session', (route) =>
		route.fulfill({ json: { enabled: true, guestView: false, user: null, sso } })
	);
}

test('the sign-in page offers single sign-on when it is configured', async ({ page }) => {
	await signedOut(page, { name: 'Authentik' });
	await page.goto('/login?next=%2Fb%2Flab');
	const link = page.getByRole('link', { name: 'Sign in with Authentik' });
	await expect(link).toHaveAttribute('href', '/api/auth/oidc/login?next=%2Fb%2Flab');
	// The password form stays.
	await expect(page.getByLabel('Password')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
});

test('no single sign-on link when it is not configured', async ({ page }) => {
	await signedOut(page, null);
	await page.goto('/login');
	await expect(page.getByLabel('Password')).toBeVisible();
	await expect(page.getByRole('link', { name: /Sign in with/ })).toHaveCount(0);
});

for (const [code, text] of [
	['expired', 'The sign-in took too long or was already used. Try again.'],
	['denied', 'The sign-in was cancelled at the provider.'],
	['failed', 'Single sign-on failed. Try again or sign in with your password.'],
	['not_linked', 'Sign in with your password first, then link it from the menu with your name.'],
	['already_linked', 'That account is already linked to another NaviDock user.'],
	['login_disabled', 'Sign-in is turned off.'],
	['unavailable', 'The sign-in provider cannot be reached.'],
	['too_many_attempts', 'Too many sign-in attempts from this address.'],
	['something-new', 'Single sign-on failed. Try again or sign in with your password.']
]) {
	test(`a failed single sign-on shows why: ${code}`, async ({ page }) => {
		await signedOut(page, { name: 'Authentik' });
		await page.goto(`/login?next=%2Fb%2Flab&sso_error=${code}`);
		await expect(page.getByRole('alert')).toContainText(text);
		await expect(page).toHaveURL(/\/login\?next=%2Fb%2Flab$/);
	});
}

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the single sign-on texts are translated', async ({ page }) => {
		await signedOut(page, { name: 'Authentik' });
		await page.goto('/login?sso_error=not_linked');
		await expect(page.getByRole('link', { name: 'Entrar con Authentik' })).toBeVisible();
		await expect(page.getByRole('alert')).toContainText('Entra primero con tu contraseña');
	});
});

type User = { name: string; source: 'session' | 'proxy'; linked: boolean };

// Signed in with login on: the session is mocked; config and the rest come
// from the real server. Other files may turn login on there meanwhile, so
// assertions look for their own message, not "the" alert.
async function signedIn(
	page: Page,
	user: User,
	sso: { name: string } | null = { name: 'Authentik' }
) {
	await page.route('/api/auth/session', (route) =>
		route.fulfill({ json: { enabled: true, guestView: false, user, sso } })
	);
}

const admin = (linked: boolean): User => ({ name: 'admin', source: 'session', linked });

async function openMenu(page: Page) {
	await page.getByLabel('Account menu for admin').click();
}

test('link single sign-on from the user menu, with the password', async ({ page }) => {
	await signedIn(page, admin(false));
	const posted: string[] = [];
	await page.route('/api/auth/oidc/link', (route) => {
		const body = route.request().postData() ?? '';
		posted.push(`${route.request().method()} ${body}`);
		if (body !== '{"password":"password1"}') {
			return route.fulfill({ status: 401, json: { error: 'invalid_credentials' } });
		}
		// The provider would send the browser back here after linking.
		return route.fulfill({ json: { url: '/?sso=linked' } });
	});
	await page.goto('/');
	await openMenu(page);
	await expect(page.getByRole('button', { name: 'Unlink single sign-on' })).toHaveCount(0);
	await page.getByRole('button', { name: 'Link single sign-on' }).click();
	const dlg = page.getByRole('dialog');
	await expect(
		dlg.getByText('Enter your password to link your account to Authentik.')
	).toBeVisible();
	await dlg.getByLabel('Current password').fill('not-it');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('The current password is wrong.')).toBeVisible();
	await dlg.getByLabel('Current password').fill('password1');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(
		page.getByRole('status').filter({ hasText: 'Your account is linked' })
	).toBeVisible();
	expect(posted).toEqual(['POST {"password":"not-it"}', 'POST {"password":"password1"}']);
	await expect(page).toHaveURL(/\/$/);
});

test('unlink single sign-on asks first and updates the menu', async ({ page }) => {
	let linked = true;
	await page.route('/api/auth/session', (route) =>
		route.fulfill({
			json: { enabled: true, guestView: false, user: admin(linked), sso: { name: 'Authentik' } }
		})
	);
	let deletes = 0;
	await page.route('/api/auth/oidc/link', (route) => {
		if (route.request().method() !== 'DELETE') return route.abort();
		deletes++;
		linked = false;
		return route.fulfill({ status: 204 });
	});
	await page.goto('/');
	await openMenu(page);
	page.once('dialog', (d) => void d.dismiss());
	await page.getByRole('button', { name: 'Unlink single sign-on' }).click();
	expect(deletes).toBe(0);

	await openMenu(page);
	page.once('dialog', (d) => {
		expect(d.message()).toContain('Stop signing in with Authentik?');
		void d.accept();
	});
	await page.getByRole('button', { name: 'Unlink single sign-on' }).click();
	await expect.poll(() => deletes).toBe(1);
	await openMenu(page);
	await expect(page.getByRole('button', { name: 'Link single sign-on' })).toBeVisible();
});

test('no single sign-on items without a provider or for proxy users', async ({ page }) => {
	await signedIn(page, admin(false), null);
	await page.goto('/');
	await openMenu(page);
	await expect(page.getByRole('button', { name: 'Change password' })).toBeVisible();
	await expect(page.getByRole('button', { name: /single sign-on/ })).toHaveCount(0);

	await page.unroute('/api/auth/session');
	await signedIn(page, { name: 'ana', source: 'proxy', linked: false });
	await page.reload();
	await expect(page.getByTestId('proxy-user')).toHaveText('ana');
	await expect(page.getByRole('button', { name: /single sign-on/ })).toHaveCount(0);
});

test('a failed link shows why on the dashboard', async ({ page }) => {
	await signedIn(page, admin(false));
	await page.goto('/?sso_error=already_linked');
	await expect(
		page
			.getByRole('alert')
			.filter({ hasText: 'That account is already linked to another NaviDock user.' })
	).toBeVisible();
	await expect(page).toHaveURL(/\/$/);
});

test('the provider being down when linking is explained', async ({ page }) => {
	await signedIn(page, admin(false));
	await page.route('/api/auth/oidc/link', (route) =>
		route.fulfill({ status: 503, json: { error: 'sso_unavailable' } })
	);
	await page.goto('/');
	await openMenu(page);
	await page.getByRole('button', { name: 'Link single sign-on' }).click();
	const dlg = page.getByRole('dialog');
	await dlg.getByLabel('Current password').fill('password1');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);
	await expect(
		page.getByRole('alert').filter({ hasText: 'The sign-in provider cannot be reached.' })
	).toBeVisible();
});
