import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';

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
		// Escape closes it (the header-button test checks the focus returns).
		await page.keyboard.press('Escape');
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('AC3: Ctrl+K inside a text field is left to the field', async ({ page, request }) => {
		await seed(
			request,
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
								title: 'Web',
								span: 4,
								cards: [{ id: 'q', type: 'search', w: 2, h: 1, options: {} }]
							}
						]
					}
				]
			})
		);
		await page.goto('/');
		const input = page.getByRole('searchbox', { name: 'Search the web' });
		await input.focus();
		await page.keyboard.press('Control+k');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await expect(input).toBeFocused();
	});

	test('on a phone the board tabs stay side by side next to the Search button', async ({
		page,
		request
	}) => {
		const board = (n: number) => ({
			id: `b${n}`,
			slug: `b${n}`,
			title: `Board ${n}`,
			sections: []
		});
		await seed(
			request,
			JSON.stringify({ version: SCHEMA_VERSION, boards: [board(1), board(2), board(3)] })
		);
		await page.setViewportSize({ width: 375, height: 812 });
		await page.goto('/');
		const tabs = page.getByRole('navigation', { name: 'Boards' }).getByRole('link');
		await expect(tabs).toHaveCount(3);
		const ys = await tabs.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().top));
		expect(new Set(ys).size).toBe(1);
		await expect(page.getByRole('button', { name: 'Quick search' })).toBeVisible();
	});

	test('AC3: the sign-in page opens nothing, and nothing pops up after signing in', async ({
		page,
		request
	}) => {
		const user = { username: 'admin', password: 'password1' };
		const off = async () => {
			const body = { enabled: false, guestView: false };
			let res = await request.put('/api/auth/settings', { data: body });
			if (res.status() === 401) {
				await request.post('/api/auth/login', { data: user });
				res = await request.put('/api/auth/settings', { data: body });
			}
			expect(res.ok()).toBe(true);
		};
		await off();
		try {
			const on = await request.put('/api/auth/settings', {
				data: { enabled: true, guestView: false, admin: user }
			});
			expect(on.ok()).toBe(true);
			await page.goto('/');
			await expect(page).toHaveURL(/\/login/);
			await page.getByRole('heading').first().click();
			await page.keyboard.press('Control+k');
			await expect(page.getByRole('dialog')).toHaveCount(0);

			await page.getByLabel('Username').fill(user.username);
			await page.getByLabel('Password').fill(user.password);
			await page.getByRole('button', { name: 'Sign in' }).click();
			await expect(page).toHaveURL(/\/$/);
			await expect(page.getByRole('navigation', { name: /Boards|Tableros/ })).toBeVisible();
			await page.waitForTimeout(500);
			await expect(page.getByRole('dialog')).toHaveCount(0);
		} finally {
			await off();
		}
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
