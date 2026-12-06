import { expect, test } from '@playwright/test';

test.describe('home (en)', () => {
	test.use({ locale: 'en-US' });

	test('shows the title and the backend health', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('NaviDock');
		await expect(page.getByTestId('health')).toHaveText(/^Server online · version /);
		await expect(page.locator('html')).toHaveAttribute('lang', 'en');
	});

	test('unknown routes are served by the app (client-side routing)', async ({ page }) => {
		const res = await page.goto('/some/client/route');
		expect(res?.status()).toBe(200);
		// The SPA booted and rendered its own not-found page.
		await expect(page.getByRole('heading', { level: 1 })).toHaveText('404');
	});
});

test.describe('home (es)', () => {
	test.use({ locale: 'es-ES' });

	test('is translated', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByTestId('health')).toHaveText(/^Servidor en línea · versión /);
		await expect(page.locator('html')).toHaveAttribute('lang', 'es');
	});
});
