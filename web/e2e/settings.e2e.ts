import type { Page } from '@playwright/test';
import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US' });

// A made-up icon host, answered by the test itself: never the real network.
const ICON = 'http://icons.test/jellyfin.svg';
const SVG =
	'<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>';

let iconRequests = 0;

test.beforeEach(async ({ page, request }) => {
	iconRequests = 0;
	await page.route('http://icons.test/**', (route) => {
		iconRequests++;
		return route.fulfill({ contentType: 'image/svg+xml', body: SVG });
	});
	const doc = JSON.parse(fixture('config.json')) as {
		boards: { sections: { cards: { options: Record<string, unknown> }[] }[] }[];
	};
	doc.boards[0].sections[0].cards[0].options.icon = ICON; // Jellyfin
	await seed(request, JSON.stringify(doc));
});

const jellyfin = (page: Page) => page.getByRole('link', { name: /Jellyfin/ });

async function setRemoteIcons(page: Page, load: boolean) {
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Dashboard settings' }).click();
	const dlg = page.getByRole('dialog', { name: 'Dashboard settings' });
	await dlg.getByLabel('Load icons from other sites').setChecked(load);
	await dlg.getByRole('button', { name: 'Apply' }).click();
}

test('remote icons load by default', async ({ page }) => {
	await page.goto('/');
	await expect(jellyfin(page).locator('img')).toHaveAttribute('src', ICON);
	await expect.poll(() => iconRequests).toBeGreaterThan(0);
});

test('blocking remote icons shows the letter and makes no request', async ({ page, request }) => {
	await page.goto('/');
	await setRemoteIcons(page, false);
	// The edit preview follows the draft before saving.
	const editCard = page.getByRole('button', { name: 'Jellyfin', exact: true });
	await expect(editCard.locator('img')).toHaveCount(0);
	await expect(editCard).toContainText('J');
	// Saving this setting makes the app reload the page by itself (the CSP
	// depends on it), so wait for that reload instead of racing it with ours.
	iconRequests = 0;
	const reloaded = page.waitForEvent('load');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await reloaded;

	const doc = (await (await request.get('/api/config')).json()) as {
		version: number;
		settings?: { blockRemoteIcons?: boolean };
	};
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(doc.settings).toEqual({ blockRemoteIcons: true });

	await expect(jellyfin(page)).toBeVisible();
	await expect(jellyfin(page).locator('img')).toHaveCount(0);
	await expect(jellyfin(page)).toContainText('J');
	await expect(page.getByRole('link', { name: /Sonarr/ })).toContainText('📺');
	expect(iconRequests).toBe(0);

	// Turning it back on removes the setting from the file.
	await setRemoteIcons(page, true);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	await expect(jellyfin(page).locator('img')).toHaveAttribute('src', ICON);
	const after = (await (await request.get('/api/config')).json()) as Record<string, unknown>;
	expect(after).not.toHaveProperty('settings');
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('the settings dialog is translated', async ({ page }) => {
		await page.goto('/');
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page.getByRole('button', { name: 'Ajustes del panel' }).click();
		await expect(
			page
				.getByRole('dialog', { name: 'Ajustes del panel' })
				.getByLabel('Cargar iconos de otros sitios')
		).toBeChecked();
	});
});
