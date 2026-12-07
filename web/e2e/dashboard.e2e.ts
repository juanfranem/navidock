import { expect, fixture, seed, test } from './helpers';

test.use({ locale: 'en-US' });

test.beforeEach(async ({ request }) => {
	await seed(request, fixture('config.json'));
});

test.describe('boards and navigation', () => {
	test('/ shows the first board and the nav marks it', async ({ page }) => {
		await page.goto('/');
		const nav = page.getByRole('navigation', { name: 'Boards' });
		await expect(nav.getByRole('link')).toHaveText(['Home', 'Lab']);
		await expect(nav.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
	});

	test('/b/<slug> shows that board', async ({ page }) => {
		await page.goto('/');
		await page
			.getByRole('navigation', { name: 'Boards' })
			.getByRole('link', { name: 'Lab' })
			.click();
		await expect(page).toHaveURL(/\/b\/lab$/);
		await expect(page.getByRole('link', { name: 'Proxmox' })).toBeVisible();
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toHaveCount(0);
		await expect(
			page.getByRole('navigation', { name: 'Boards' }).getByRole('link', { name: 'Lab' })
		).toHaveAttribute('aria-current', 'page');
	});

	test('an unknown board slug says so', async ({ page }) => {
		await page.goto('/b/nope');
		await expect(page.getByText('This board does not exist.')).toBeVisible();
		await expect(page.getByRole('link', { name: 'Back to the dashboard' })).toBeVisible();
	});
});

test.describe('empty and error states', () => {
	test('no boards shows the empty state', async ({ page, request }) => {
		await seed(request, '{"version":1,"boards":[]}');
		await page.goto('/');
		await expect(page.getByTestId('empty')).toHaveText(/No boards yet/);
		await expect(page.getByRole('button', { name: 'Import config' })).toBeVisible();
	});

	test('a failing API shows an error with retry', async ({ page }) => {
		let fail = true;
		await page.route('**/api/config', (route) =>
			fail ? route.fulfill({ status: 500, body: '{"error":"internal"}' }) : route.continue()
		);
		await page.goto('/');
		await expect(page.getByText('Could not load the dashboard.')).toBeVisible();
		fail = false;
		await page.getByRole('button', { name: 'Retry' }).click();
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
	});
});

test.describe('layout', () => {
	const cardLabels = ['Jellyfin', 'Sonarr', 'radarr', 'Router'];

	test('wide screen: span 2 section is twice as wide, cards in order', async ({ page }) => {
		await page.setViewportSize({ width: 1440, height: 900 });
		await page.goto('/');
		await expect(page.locator('.board')).toHaveAttribute('data-columns', '4');
		const [media, tools] = await page.getByTestId('section').all();
		const mw = (await media.boundingBox())!.width;
		const tw = (await tools.boundingBox())!.width;
		expect(tw / mw).toBeGreaterThan(1.9);
		expect(tw / mw).toBeLessThan(2.3);
		// Each card fills exactly its grid cell (no overflow onto the next row).
		for (const cell of await page.getByTestId('card').all()) {
			const c = (await cell.boundingBox())!;
			const k = (await cell.locator('.card').boundingBox())!;
			expect(Math.abs(k.height - c.height)).toBeLessThan(1);
		}
		await expect(page.getByTestId('card')).toHaveText(cardLabels.map((l) => new RegExp(l)));
	});

	test('phone: one column, sections full width', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 800 });
		await page.goto('/');
		await expect(page.locator('.board')).toHaveAttribute('data-columns', '1');
		const [media, tools] = await page.getByTestId('section').all();
		const mw = (await media.boundingBox())!.width;
		const tw = (await tools.boundingBox())!.width;
		expect(Math.abs(tw - mw)).toBeLessThan(2);
		// Narrow cards keep their label visible.
		const label = page.getByRole('link', { name: 'radarr' }).locator('.label');
		expect((await label.boundingBox())!.width).toBeGreaterThan(20);
		await expect(page.getByTestId('card')).toHaveText(cardLabels.map((l) => new RegExp(l)));
	});
});

test.describe('link cards', () => {
	test('links, new tab and icons', async ({ page }) => {
		await page.goto('/');
		const jelly = page.getByRole('link', { name: 'Jellyfin' });
		await expect(jelly).toHaveAttribute('href', 'http://jellyfin.home.lan:8096');
		await expect(jelly).toHaveAttribute('target', '_blank');
		await expect(jelly).toHaveAttribute('rel', 'noopener noreferrer');
		// The icon URL 404s, so the card falls back to the first letter.
		await expect(jelly.locator('.icon')).toHaveText('J');

		const sonarr = page.getByRole('link', { name: 'Sonarr' });
		await expect(sonarr).not.toHaveAttribute('target', /.*/);
		await expect(sonarr.locator('.icon')).toHaveText('📺');

		await expect(page.getByRole('link', { name: 'radarr' }).locator('.icon')).toHaveText('R');
	});
});

test.describe('export and import', () => {
	test('export downloads the exact config', async ({ page, request }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		const download = page.waitForEvent('download');
		await page.getByRole('button', { name: 'Export config' }).click();
		const file = await download;
		expect(file.suggestedFilename()).toMatch(/^navidock-config-\d{4}-\d{2}-\d{2}\.json$/);
		const content = await file.createReadStream().then(async (s) => {
			const chunks: Buffer[] = [];
			for await (const c of s) chunks.push(c as Buffer);
			return Buffer.concat(chunks).toString('utf8');
		});
		expect(content).toBe(await (await request.get('/api/config')).text());
	});

	test('import replaces the dashboard after confirmation', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		const lab = JSON.parse(fixture('config.json')) as { boards: unknown[] };
		lab.boards = lab.boards.slice(1);
		await page.getByTestId('import-file').setInputFiles({
			name: 'lab.json',
			mimeType: 'application/json',
			buffer: Buffer.from(JSON.stringify({ version: 1, boards: lab.boards }))
		});
		const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
		await expect(dialog).toContainText('lab.json');
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(page.getByRole('link', { name: 'Proxmox' })).toBeVisible();
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toHaveCount(0);
		await expect(page.getByTestId('import-notice')).toContainText('Dashboard imported.');
	});

	test('an import refused for login says to sign in', async ({ page, request }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		await page.route('/api/config', (route) =>
			route.request().method() === 'PUT'
				? route.fulfill({ status: 401, json: { error: 'unauthenticated' } })
				: route.fallback()
		);
		await page.getByTestId('import-file').setInputFiles({
			name: 'empty.json',
			mimeType: 'application/json',
			buffer: Buffer.from(JSON.stringify({ version: 1, boards: [] }))
		});
		const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(page.getByTestId('import-notice')).toContainText('Sign in to save changes.');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		expect(
			((await (await request.get('/api/config')).json()) as { boards: unknown[] }).boards.length
		).toBeGreaterThan(0);
	});

	test('a save from elsewhere during import asks to confirm again', async ({ page, request }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		await page.getByTestId('import-file').setInputFiles({
			name: 'empty.json',
			mimeType: 'application/json',
			buffer: Buffer.from('{"version":1,"boards":[]}')
		});
		// Another tab saves while the dialog is open: our ETag is now stale.
		await seed(request, fixture('invalid-url.json').replace('ftp://', 'https://'));
		const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(dialog.getByRole('alert')).toContainText('The dashboard changed');
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(page.getByTestId('empty')).toBeVisible();
	});

	test('a stale import that is then rejected shows only the problems', async ({
		page,
		request
	}) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		await page.getByTestId('import-file').setInputFiles({
			name: 'invalid-url.json',
			mimeType: 'application/json',
			buffer: Buffer.from(fixture('invalid-url.json'))
		});
		// Another tab saves something different: our ETag is now stale.
		await seed(request, '{"version":1,"boards":[]}');
		const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(dialog.getByRole('alert')).toContainText('The dashboard changed');
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		const notice = page.getByTestId('import-notice');
		await expect(notice).toContainText('The file was rejected:');
		await expect(notice).not.toContainText('The dashboard changed');
	});

	test('an import in flight cannot be cancelled', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		let release!: () => void;
		const held = new Promise<void>((r) => (release = r));
		await page.route('**/api/config', async (route) => {
			if (route.request().method() === 'PUT') await held;
			await route.continue();
		});
		await page.getByTestId('import-file').setInputFiles({
			name: 'empty.json',
			mimeType: 'application/json',
			buffer: Buffer.from('{"version":1,"boards":[]}')
		});
		const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
		await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeDisabled();
		await page.keyboard.press('Escape');
		await expect(dialog).toBeVisible();
		release();
		await expect(page.getByTestId('empty')).toBeVisible();
	});

	test('import is disabled until the config has loaded', async ({ page }) => {
		await page.route('**/api/config', (route) =>
			route.fulfill({ status: 500, body: '{"error":"internal"}' })
		);
		await page.goto('/');
		await expect(page.getByText('Could not load the dashboard.')).toBeVisible();
		await expect(page.getByRole('button', { name: 'Import config' })).toBeDisabled();
	});

	test('a fixed icon replaces the letter fallback', async ({ page }) => {
		await page.goto('/');
		const jelly = page.getByRole('link', { name: 'Jellyfin' });
		await expect(jelly.locator('.icon')).toHaveText('J');
		const doc = JSON.parse(fixture('config.json')) as {
			boards: { sections: { cards: { options: { icon: string } }[] }[] }[];
		};
		doc.boards[0].sections[0].cards[0].options.icon = '🎬';
		await page.getByTestId('import-file').setInputFiles({
			name: 'fixed.json',
			mimeType: 'application/json',
			buffer: Buffer.from(JSON.stringify(doc))
		});
		await page.getByRole('button', { name: 'Replace dashboard' }).click();
		await expect(jelly.locator('.icon')).toHaveText('🎬');
	});

	test('cancelling an import changes nothing', async ({ page }) => {
		await page.goto('/');
		await page.getByTestId('import-file').setInputFiles({
			name: 'empty.json',
			mimeType: 'application/json',
			buffer: Buffer.from('{"version":1,"boards":[]}')
		});
		await page.getByRole('button', { name: 'Cancel' }).click();
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
	});

	test('a file that is not JSON is rejected without a request', async ({ page }) => {
		await page.goto('/');
		let puts = 0;
		page.on('request', (r) => {
			if (r.method() === 'PUT') puts++;
		});
		await page.getByTestId('import-file').setInputFiles({
			name: 'notes.txt',
			mimeType: 'text/plain',
			buffer: Buffer.from('hello')
		});
		await expect(page.getByTestId('import-notice')).toContainText(
			'"notes.txt" is not a valid JSON file.'
		);
		expect(puts).toBe(0);
	});

	test('a rejected file lists each problem', async ({ page }) => {
		await page.goto('/');
		await page.getByTestId('import-file').setInputFiles({
			name: 'invalid-url.json',
			mimeType: 'application/json',
			buffer: Buffer.from(fixture('invalid-url.json'))
		});
		await page.getByRole('button', { name: 'Replace dashboard' }).click();
		const notice = page.getByTestId('import-notice');
		await expect(notice).toContainText('The file was rejected:');
		await expect(notice).toContainText(
			'boards[0].sections[0].cards[0].options.url: must be an http:// or https:// address'
		);
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
	});
});

test.describe('spanish', () => {
	test.use({ locale: 'es-ES' });

	test('dashboard chrome is translated', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('navigation', { name: 'Tableros' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Exportar configuración' })).toBeVisible();
		// User content is never translated.
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
	});
});
