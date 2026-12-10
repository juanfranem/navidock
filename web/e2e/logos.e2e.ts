import { expect, seed, SCHEMA_VERSION, test } from './helpers';

// Service logos (M22d, ADR 0087): files under /_app/immutable/, fetched only
// when a logo is on screen, never from another origin.

test.use({ locale: 'en-US', viewport: { width: 1440, height: 1100 } });

// Vite resolves the file against the page, so the attribute holds the same-origin
// absolute URL of a hashed file under /_app/immutable/ (AC3, AC6).
const JELLYFIN_URL = /^https?:\/\/127\.0\.0\.1:\d+\/_app\/immutable\/assets\/jellyfin\..+\.svg$/;

test.beforeEach(async ({ request }) => {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			connections: [
				{ id: 'k1', integration: 'jellyfin', name: 'Media', options: { url: 'http://127.0.0.1:9' } }
			],
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{
							id: 'sMedia',
							title: 'Media',
							span: 4,
							// A card that has a logo, so "no logo in view mode" can fail (AC6).
							cards: [
								{
									id: 'cPlaying',
									type: 'jellyfin.now-playing',
									w: 2,
									h: 2,
									options: { connection: 'k1' }
								}
							]
						}
					]
				}
			]
		})
	);
});

test('logos load only where they are shown, from this origin', async ({ page, baseURL }) => {
	const svgs: string[] = [];
	page.on('request', (r) => {
		if (new URL(r.url()).pathname.endsWith('.svg')) svgs.push(r.url());
	});

	await page.goto('/');
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
	await page.waitForLoadState('networkidle');
	expect(svgs).toEqual([]);

	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).click();
	const picker = page.getByRole('dialog', { name: 'What kind of card?' });
	const jellyfin = picker.getByRole('button', { name: /^Jellyfin/ }).first();
	const logo = jellyfin.locator('img');
	await expect(logo).toBeVisible();
	await expect(logo).toHaveAttribute('alt', '');
	await expect(logo).toHaveAttribute('src', JELLYFIN_URL);
	await expect.poll(() => svgs.length).toBeGreaterThan(0);
	for (const u of svgs) expect(new URL(u).origin).toBe(new URL(baseURL ?? '').origin);

	// Every integration row has a logo or a fallback (glyph svg or letter).
	const rows = picker.locator('section li button');
	const n = await rows.count();
	expect(n).toBeGreaterThan(10);
	for (let i = 0; i < n; i++) {
		await expect(rows.nth(i).locator('.tile')).toHaveCount(1);
	}
	// Speedtest has no logo file: its row shows the category glyph, not an <img>.
	const noLogo = picker.getByRole('button', { name: /^Speedtest/ }).first();
	await expect(noLogo.locator('svg.glyph')).toHaveCount(1);
	await expect(noLogo.locator('img')).toHaveCount(0);
});

test('connections and edit-mode faces show the logo before the name', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await toolbar.getByRole('button', { name: 'Connections' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Service').selectOption({ label: 'Jellyfin server' });
	await form.getByLabel('Name', { exact: true }).fill('Den');
	await form.getByLabel('Server address').fill('http://127.0.0.1:9');
	await form.getByLabel('API key').fill('k');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(
		list.getByTestId('connection').filter({ hasText: 'Den' }).locator('img')
	).toHaveAttribute('src', JELLYFIN_URL);
	await list.getByRole('button', { name: 'Close' }).click();

	await page.getByRole('button', { name: '+ Add card' }).click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: 'Jellyfin: recently added', exact: true })
		.click();
	const card = page.getByRole('dialog', { name: 'New card: Jellyfin: recently added' });
	await card.getByLabel('Jellyfin server').selectOption({ label: 'Den' });
	await card.getByRole('button', { name: 'Apply' }).click();
	const face = page.getByTestId('integration-face').filter({ hasText: 'Jellyfin: recently added' });
	await expect(face).toHaveText('Jellyfin: recently added');
	await expect(face.locator('xpath=preceding-sibling::*[1]').locator('img')).toBeVisible();
});
