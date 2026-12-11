import { expect, fixture, seed, test } from './helpers';

test.use({ locale: 'en-US' });

test.beforeEach(async ({ request }) => {
	await seed(request, fixture('config.json'));
});

const box = (page: import('@playwright/test').Page) =>
	page.getByRole('dialog', { name: 'Quick search' }).getByRole('combobox');

/** The dashboard, loaded and ready for the shortcut. */
async function load(page: import('@playwright/test').Page) {
	await page.goto('/');
	await expect(page.getByRole('navigation', { name: /Boards|Tableros/ })).toBeVisible();
}

test.describe('quick search', () => {
	test('AC3, AC7: Ctrl+K opens it, focuses the box, and its code loads only then', async ({
		page
	}) => {
		const scripts: string[] = [];
		page.on('request', (r) => {
			if (r.url().includes('/_app/immutable/') && r.url().endsWith('.js')) scripts.push(r.url());
		});
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		await page.waitForLoadState('networkidle');
		const before = scripts.length;
		await page.keyboard.press('Control+k');
		await expect(box(page)).toBeFocused();
		expect(scripts.length).toBeGreaterThan(before);
		// Escape closes it and gives the focus back.
		await page.keyboard.press('Escape');
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('AC3: the header button opens it', async ({ page }) => {
		await load(page);
		await page.getByRole('button', { name: 'Quick search' }).click();
		await expect(box(page)).toBeFocused();
		await page.keyboard.press('Escape');
		await expect(page.getByRole('button', { name: 'Quick search' })).toBeFocused();
	});

	test('AC3: does nothing in edit mode or while another dialog is open', async ({ page }) => {
		await load(page);
		await page.getByRole('button', { name: 'Quick search' }).click();
		await expect(box(page)).toBeFocused();
		// Another dialog (the open one) is up: a second press must not stack a new one.
		await page.keyboard.press('Control+k');
		await expect(page.getByRole('dialog')).toHaveCount(1);
		await page.keyboard.press('Escape');

		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		await page.keyboard.press('Control+k');
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('AC4, AC5: arrows move, Enter on a board goes to it', async ({ page }) => {
		await load(page);
		await page.keyboard.press('Control+k');
		const input = box(page);
		await expect(input).toHaveAttribute('role', 'combobox');
		// Empty query: the boards, announced.
		await expect(page.getByRole('dialog').getByRole('status')).toContainText('2 results');
		await expect(page.getByRole('option')).toHaveText([/Home/, /Lab/]);
		await input.press('ArrowDown');
		const active = await input.getAttribute('aria-activedescendant');
		expect(active).toBeTruthy();
		await expect(page.locator(`[id="${active}"]`)).toHaveText(/Lab/);
		await input.press('Enter');
		await expect(page).toHaveURL(/\/b\/lab$/);
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('AC5: a link opens with the card setting (new tab with noopener)', async ({
		page,
		context
	}) => {
		await context.route('http://jellyfin.home.lan:8096/**', (r) =>
			r.fulfill({ status: 200, body: 'jf' })
		);
		await context.route('http://sonarr.home.lan/**', (r) => r.fulfill({ status: 200, body: 'sn' }));
		await load(page);
		await page.keyboard.press('Control+k');
		await box(page).fill('jelly');
		await expect(page.getByRole('dialog').getByRole('status')).toContainText('1 result');
		const popup = context.waitForEvent('page');
		await box(page).press('Enter');
		const tab = await popup;
		await expect(tab).toHaveURL(/jellyfin\.home\.lan:8096/);
		expect(await tab.evaluate(() => window.opener === null)).toBe(true);
		await tab.close();

		// Sonarr has no newTab: it opens in the same tab.
		await page.keyboard.press('Control+k');
		await box(page).fill('sonarr');
		await box(page).press('Enter');
		await expect(page).toHaveURL(/sonarr\.home\.lan/);
	});

	test('AC4: no matches says so', async ({ page }) => {
		await load(page);
		await page.keyboard.press('Control+k');
		await box(page).fill('zzzz');
		await expect(page.getByRole('dialog').getByRole('status')).toContainText('No results');
		await expect(page.getByRole('option')).toHaveCount(0);
	});
});

test.describe('quick search (es)', () => {
	test.use({ locale: 'es-ES' });

	test('is translated', async ({ page }) => {
		await load(page);
		await page.getByRole('button', { name: 'Búsqueda rápida' }).click();
		await expect(page.getByRole('dialog', { name: 'Búsqueda rápida' })).toBeVisible();
		await expect(page.getByRole('dialog').getByRole('status')).toContainText('2 resultados');
	});
});
