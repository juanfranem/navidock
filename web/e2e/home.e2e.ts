import { expect, test } from './helpers';

test.describe('home (en)', () => {
	test.use({ locale: 'en-US' });

	test('shows the title and the backend health', async ({ page }) => {
		const res = await page.goto('/');
		expect(res?.headers()['content-security-policy']).toContain("script-src 'self' 'sha256-");
		await expect(page.getByRole('link', { name: 'NaviDock' })).toBeVisible();
		await expect(page).toHaveTitle('NaviDock');
		await expect(page.getByTestId('health')).toHaveText(/^Server online · version /);
		await expect(page.locator('html')).toHaveAttribute('lang', 'en');
	});

	test('unknown routes are served by the app (client-side routing)', async ({ page }) => {
		const res = await page.goto('/some/client/route');
		expect(res?.status()).toBe(200);
		// The SPA booted and rendered its own not-found page.
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('404');
		await expect(page.getByTestId('error-message')).toHaveText('Page not found');
	});
});

test.describe('home (es)', () => {
	test.use({ locale: 'es-ES' });

	test('is translated', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByTestId('health')).toHaveText(/^Servidor en línea · versión /);
		await expect(page.locator('html')).toHaveAttribute('lang', 'es');
	});

	test('the not-found page is translated', async ({ page }) => {
		await page.goto('/no/existe');
		await expect(page.getByTestId('error-message')).toHaveText('Página no encontrada');
		await expect(page.getByRole('link', { name: 'Volver al panel' })).toBeVisible();
	});
});
