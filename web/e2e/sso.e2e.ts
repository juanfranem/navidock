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
