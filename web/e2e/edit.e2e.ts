import type { APIRequestContext, Locator, Page } from '@playwright/test';
import { alerts, expect, fixture, seed, test, pickCard, setSize, SCHEMA_VERSION } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

test.beforeEach(async ({ request }) => {
	await seed(request, fixture('config.json'));
});

interface Doc {
	boards: {
		id: string;
		slug: string;
		title: string;
		sections: {
			id: string;
			title: string;
			span: number;
			icon?: string;
			cards: { id: string; w: number; h: number; options: { label: string; url: string } }[];
		}[];
	}[];
}

async function serverDoc(request: APIRequestContext): Promise<Doc> {
	return (await (await request.get('/api/config')).json()) as Doc;
}

/** Card labels per section of a board on the server, e.g. ["Media: Jellyfin,Sonarr"]. */
async function serverOrder(request: APIRequestContext, board = 0): Promise<string[]> {
	const doc = await serverDoc(request);
	return doc.boards[board].sections.map(
		(s) => `${s.title}: ${s.cards.map((c) => c.options.label).join(',')}`
	);
}

async function startEditing(page: Page, path = '/') {
	await page.goto(path);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

const handle = (page: Page, label: string) =>
	page.getByRole('button', { name: `Move ${label}`, exact: true });

/** Drags with the mouse from a handle to a point inside `to` (fractions of its box). */
async function mouseDrag(page: Page, from: Locator, to: Locator, fx: number, fy: number) {
	const a = (await from.boundingBox())!;
	const b = (await to.boundingBox())!;
	await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
	await page.mouse.down();
	await page.mouse.move(a.x + a.width / 2 + 8, a.y + a.height / 2 + 8, { steps: 2 });
	await page.mouse.move(b.x + b.width * fx, b.y + b.height * fy, { steps: 12 });
	await page.mouse.up();
}

test.describe('entering and leaving', () => {
	test('edit code is loaded only when entering edit mode', async ({ page }) => {
		const scripts: string[] = [];
		page.on('request', (r) => {
			if (r.resourceType() === 'script') scripts.push(r.url());
		});
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		const before = scripts.length;
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		expect(scripts.length).toBeGreaterThan(before);
	});

	test('a successful save says "Saved" in a status region', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await save(page);
		await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible();
		await expect(page.getByRole('alert').filter({ hasText: 'Saved' })).toHaveCount(0);
		// Close button has a name; the message goes away.
		await page.getByRole('button', { name: 'Dismiss message' }).click();
		await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toHaveCount(0);
	});

	test('cancel discards the draft after confirming', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		page.once('dialog', (d) => void d.accept());
		await page.getByRole('button', { name: 'Cancel', exact: true }).click();
		await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
		await expect(page.getByRole('navigation', { name: 'Boards' }).getByRole('link')).toHaveText([
			'Home',
			'Lab'
		]);
		expect((await serverDoc(request)).boards.map((b) => b.slug)).toEqual(['home', 'lab']);
	});

	test('a save refused for login keeps the draft and edit mode', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await page.route('/api/config', (route) =>
			route.request().method() === 'PUT'
				? route.fulfill({ status: 401, json: { error: 'unauthenticated' } })
				: route.fallback()
		);
		// A full reload would drop this marker.
		await page.evaluate(() => ((window as unknown as { marker: boolean }).marker = true));
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(alerts(page)).toHaveText('Sign in to save changes.');
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		await expect(page.getByRole('navigation', { name: 'Boards' }).getByRole('link')).toHaveText([
			'Lab',
			'Home'
		]);
		expect(await page.evaluate(() => (window as unknown as { marker?: boolean }).marker)).toBe(
			true
		);
		expect((await serverDoc(request)).boards.map((b) => b.slug)).toEqual(['home', 'lab']);
	});

	test('the alert region is in the page before any error, so the first one is announced', async ({
		page
	}) => {
		await page.goto('/');
		await expect(page.getByTestId('toasts-error')).toHaveAttribute('role', 'alert');
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
	});

	for (const [name, answer, reason] of [
		['a server error', { status: 500, json: { error: 'boom' } }, 'Saving failed (HTTP 500).'],
		['an unreachable server', { abort: true }, 'The server could not be reached.']
	] as const) {
		test(`a save that fails with ${name} shows an error toast`, async ({ page, request }) => {
			await startEditing(page);
			await page.getByRole('button', { name: 'Move board right' }).click();
			await page.route('/api/config', (route) =>
				route.request().method() === 'PUT'
					? 'abort' in answer
						? route.abort('failed')
						: route.fulfill(answer)
					: route.fallback()
			);
			await page.getByRole('button', { name: 'Save', exact: true }).click();
			await expect(page.getByTestId('toasts-error')).toContainText(reason);
			await expect(page.getByTestId('toasts-ok')).toBeEmpty();
			await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
			expect((await serverDoc(request)).boards.map((b) => b.slug)).toEqual(['home', 'lab']);
		});
	}

	test('validation problems and the conflict dialog show no toast', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await page.route('/api/config', (route) =>
			route.request().method() === 'PUT'
				? route.fulfill({
						status: 422,
						json: { error: 'invalid', details: [{ path: 'boards.0.title', code: 'required' }] }
					})
				: route.fallback()
		);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByTestId('save-problems')).toBeVisible();
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
		await page.unroute('/api/config');
		await page.route('/api/config', (route) =>
			route.request().method() === 'PUT'
				? route.fulfill({ status: 412, json: { error: 'stale' } })
				: route.fallback()
		);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('alertdialog')).toBeVisible();
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
	});

	test('closing the tab with unsaved changes asks first', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		const dialog = page.waitForEvent('dialog');
		await page.close({ runBeforeUnload: true });
		expect((await dialog).type()).toBe('beforeunload');
	});
});

test.describe('boards, sections and cards', () => {
	test('create a board, a section and a card, then save', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add board' }).click();
		const boardDlg = page.getByRole('dialog', { name: 'New board' });
		await boardDlg.getByLabel('Title').fill('Media Server');
		await expect(boardDlg.getByLabel('Address (slug)')).toHaveValue('media-server');
		await boardDlg.getByRole('button', { name: 'Apply' }).click();
		await expect(page).toHaveURL(/\/b\/media-server$/);

		await page.getByRole('button', { name: '+ Add section' }).click();
		const secDlg = page.getByRole('dialog', { name: 'New section' });
		await secDlg.getByLabel('Title').fill('Apps');
		await secDlg.getByLabel('Width (columns)').selectOption('2');
		await secDlg.getByRole('button', { name: 'Apply' }).click();

		await page.getByRole('button', { name: '+ Add card' }).click();
		// The server has built-in integrations (M4e), so the type comes first.
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), /Link/);
		const cardDlg = page.getByRole('dialog', { name: 'New card' });
		await cardDlg.getByLabel('Label').fill('Plex');
		await cardDlg.getByLabel('URL', { exact: true }).fill('javascript:alert(1)');
		await cardDlg.getByRole('button', { name: 'Apply' }).click();
		await expect(cardDlg).toContainText('must be an http:// or https:// address');
		await expect(cardDlg.getByLabel('URL', { exact: true })).toBeFocused();
		await expect(cardDlg.getByLabel('URL', { exact: true })).toHaveAttribute(
			'aria-invalid',
			'true'
		);
		await cardDlg.getByLabel('URL', { exact: true }).fill('https://plex.lan:32400');
		await setSize(cardDlg, { w: 2 });
		await cardDlg.getByRole('button', { name: 'Apply' }).click();
		await expect(cardDlg).toHaveCount(0);
		await save(page);

		await page.reload();
		await expect(page.getByRole('link', { name: 'Plex' })).toHaveAttribute(
			'href',
			'https://plex.lan:32400'
		);
		const board = (await serverDoc(request)).boards[2];
		expect(board.slug).toBe('media-server');
		expect(board.sections[0]).toMatchObject({ title: 'Apps', span: 2 });
		for (const id of [board.id, board.sections[0].id, board.sections[0].cards[0].id])
			expect(id).toMatch(/^[A-Za-z0-9_-]{8}$/);
	});

	test('changing a board slug moves the URL with it', async ({ page, request }) => {
		await startEditing(page, '/b/lab');
		await page.getByRole('button', { name: 'Board settings', exact: true }).click();
		const dlg = page.getByRole('dialog', { name: 'Edit board' });
		await dlg.getByLabel('Address (slug)').fill('home');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(dlg).toContainText('duplicated');
		await dlg.getByLabel('Address (slug)').fill('homelab');
		await dlg.getByLabel('Title').fill('Homelab');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await expect(page).toHaveURL(/\/b\/homelab$/);
		await save(page);
		await expect(page.getByRole('link', { name: 'Proxmox' })).toBeVisible();
		expect((await serverDoc(request)).boards[1]).toMatchObject({
			slug: 'homelab',
			title: 'Homelab'
		});
	});

	test('move and delete a board', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		const nav = page.getByRole('navigation', { name: 'Boards' });
		await expect(nav.getByRole('link')).toHaveText(['Lab', 'Home']);
		await expect(page).toHaveURL(/\/b\/home$/);
		await page.getByRole('button', { name: 'Board settings', exact: true }).click();
		page.once('dialog', (d) => void d.accept());
		await page
			.getByRole('dialog', { name: 'Edit board' })
			.getByRole('button', { name: 'Delete board' })
			.click();
		await expect(nav.getByRole('link')).toHaveText(['Lab']);
		await save(page);
		expect((await serverDoc(request)).boards.map((b) => b.slug)).toEqual(['lab']);
	});

	test('edit and delete sections and cards', async ({ page, request }) => {
		await startEditing(page);
		// Edit a card.
		await page.getByRole('button', { name: 'Sonarr', exact: true }).click();
		const cardDlg = page.getByRole('dialog', { name: 'Edit card' });
		await expect(cardDlg.getByLabel('Icon (emoji, short text or image URL)')).toHaveValue('📺');
		await cardDlg.getByLabel('Label').fill('');
		await cardDlg.getByRole('button', { name: 'Apply' }).click();
		await expect(cardDlg).toContainText('required');
		await cardDlg.getByLabel('Label').fill('Sonarr TV');
		await cardDlg.getByLabel('Open in a new tab').check();
		await cardDlg.getByRole('button', { name: 'Apply' }).click();
		// Delete a card.
		await page.getByRole('button', { name: 'radarr', exact: true }).click();
		page.once('dialog', (d) => void d.accept());
		await page
			.getByRole('dialog', { name: 'Edit card' })
			.getByRole('button', { name: 'Delete card' })
			.click();
		// Delete a section with cards (asks), rename another.
		const tools = page.getByTestId('section').filter({ hasText: 'Tools' });
		await tools.getByRole('button', { name: 'Section settings' }).click();
		page.once('dialog', (d) => void d.accept());
		await page
			.getByRole('dialog', { name: 'Edit section' })
			.getByRole('button', { name: 'Delete section' })
			.click();
		await page.getByRole('button', { name: 'Section settings' }).click();
		const secDlg = page.getByRole('dialog', { name: 'Edit section' });
		await secDlg.getByLabel('Title').fill('Watch');
		await secDlg.getByRole('button', { name: 'Apply' }).click();
		await save(page);

		const doc = await serverDoc(request);
		expect(doc.boards[0].sections).toHaveLength(1);
		expect(doc.boards[0].sections[0].title).toBe('Watch');
		expect(doc.boards[0].sections[0].cards.map((c) => c.options)).toEqual([
			expect.objectContaining({ label: 'Jellyfin' }),
			{ label: 'Sonarr TV', url: 'http://sonarr.home.lan', icon: '📺', newTab: true }
		]);
	});
});

test.describe('drag and drop with the mouse', () => {
	test('reorder inside a section', async ({ page, request }) => {
		await startEditing(page);
		await mouseDrag(page, handle(page, 'radarr'), page.getByTestId('card').first(), 0.15, 0.5);
		await save(page);
		expect(await serverOrder(request)).toEqual(['Media: radarr,Jellyfin,Sonarr', 'Tools: Router']);
	});

	test('move to another section', async ({ page, request }) => {
		await startEditing(page);
		const router = page.getByTestId('card').filter({ hasText: 'Router' });
		// Router is half the section wide and shifts right while Sonarr passes over
		// its left half, so aim past its original right edge.
		await mouseDrag(page, handle(page, 'Sonarr'), router, 1.2, 0.5);
		await save(page);
		expect(await serverOrder(request)).toEqual(['Media: Jellyfin,radarr', 'Tools: Router,Sonarr']);
	});

	test('move into an empty section', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add section' }).click();
		const dlg = page.getByRole('dialog', { name: 'New section' });
		await dlg.getByLabel('Title').fill('Empty');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		const empty = page
			.getByTestId('section')
			.filter({ hasText: 'Empty' })
			.locator('[data-drop="cards"]');
		await mouseDrag(page, handle(page, 'Router'), empty, 0.5, 0.5);
		await save(page);
		expect(await serverOrder(request)).toEqual([
			'Media: Jellyfin,Sonarr,radarr',
			'Tools: ',
			'Empty: Router'
		]);
	});

	test('reorder sections', async ({ page, request }) => {
		await startEditing(page);
		const media = page.getByTestId('section').filter({ hasText: 'Media' });
		await mouseDrag(page, handle(page, 'Tools'), media, 0.1, 0.5);
		await save(page);
		expect((await serverOrder(request)).map((s) => s.split(':')[0])).toEqual(['Tools', 'Media']);
	});

	test('dragging near the bottom edge scrolls the page', async ({ page }) => {
		await page.setViewportSize({ width: 1440, height: 320 });
		await startEditing(page);
		const a = (await handle(page, 'Jellyfin').boundingBox())!;
		await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
		await page.mouse.down();
		await page.mouse.move(a.x + 20, 315, { steps: 6 });
		await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(0);
		await page.mouse.up();
	});

	test('a click on a handle opens the editor instead of dragging', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Jellyfin').click();
		await expect(page.getByRole('dialog', { name: 'Edit card' })).toBeVisible();
		await page.keyboard.press('Escape');
		await expect(handle(page, 'Jellyfin')).toBeFocused();
	});
});

test.describe('card editor panel', () => {
	test('opens as a panel on the right edge and closes with Escape or Close', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Jellyfin').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		await expect(dlg).toBeVisible();
		const box = (await dlg.boundingBox())!;
		const view = page.viewportSize()!;
		expect(Math.round(box.x + box.width)).toBe(view.width);
		expect(Math.round(box.y)).toBe(0);
		expect(Math.round(box.height)).toBe(view.height);
		expect(box.width).toBeLessThan(view.width / 2);
		// Focus stays inside while open.
		for (let i = 0; i < 25; i++) await page.keyboard.press('Tab');
		expect(await dlg.evaluate((d) => d.contains(document.activeElement))).toBe(true);
		await page.keyboard.press('Escape');
		await expect(dlg).toHaveCount(0);
		await expect(handle(page, 'Jellyfin')).toBeFocused();
		// The Cancel button also leaves it.
		await handle(page, 'Jellyfin').click();
		await dlg.getByRole('button', { name: 'Cancel' }).click();
		await expect(dlg).toHaveCount(0);
		await expect(handle(page, 'Jellyfin')).toBeFocused();
	});

	test('the preview of a link card follows the form before Apply (M22j AC3)', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		const preview = dlg.getByRole('group', { name: 'Preview' });
		await expect(preview).toContainText('Sonarr');
		await dlg.getByLabel('Label').fill('Sonarr TV');
		await expect(preview).toContainText('Sonarr TV');
		await dlg.getByLabel('Icon (emoji, short text or image URL)').fill('🎬');
		await expect(preview).toContainText('🎬');
		await dlg.getByLabel('Style').selectOption('tile');
		await expect(preview.locator('.cell')).toHaveAttribute('data-variant', 'tile');
		// Nothing reached the draft yet.
		await dlg.getByRole('button', { name: 'Cancel' }).click();
		await expect(handle(page, 'Sonarr')).toBeVisible();
	});

	test('the preview asks for nothing, is inert and only its label is announced (M22j AC5)', async ({
		page
	}) => {
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		const preview = dlg.getByRole('group', { name: 'Preview' });
		await expect(preview).toContainText('Sonarr');
		const requests: string[] = [];
		page.on('request', (r) => requests.push(r.url()));
		await dlg.getByLabel('Label').fill('Sonarr 4K');
		await dlg.getByLabel('Icon (emoji, short text or image URL)').fill('🎬');
		await expect(preview).toContainText('Sonarr 4K');
		await preview.locator('.cell').click({ force: true });
		expect(requests).toEqual([]);
		await expect(preview.locator('.cell')).toHaveAttribute('inert', '');
		await expect(preview.getByRole('link')).toHaveCount(0);
		await expect(preview.getByRole('button')).toHaveCount(0);
		await expect(preview).toMatchAriaSnapshot('- group "Preview"');
	});

	test('typing an image URL in Icon never loads it in the preview (M22j AC5)', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		const preview = dlg.getByRole('group', { name: 'Preview' });
		const requests: string[] = [];
		page.on('request', (r) => requests.push(r.url()));
		await dlg
			.getByLabel('Icon (emoji, short text or image URL)')
			.pressSequentially('https://icons.invalid/sonarr.png');
		await dlg.getByLabel('Label').fill('Sonarr 5');
		await expect(preview).toContainText('Sonarr 5');
		await expect(preview.locator('img')).toHaveCount(0);
		expect(requests.filter((u) => u.includes('icons.invalid'))).toEqual([]);
	});

	test('on a short screen the form keeps room for its fields (M22j)', async ({ page }) => {
		await page.setViewportSize({ width: 800, height: 375 });
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		const label = dlg.getByLabel('Label');
		await label.scrollIntoViewIfNeeded();
		await label.fill('Sonarr short');
		await expect(label).toHaveValue('Sonarr short');
		const box = await dlg.locator('.fields').boundingBox();
		expect(box?.height ?? 0).toBeGreaterThanOrEqual(150);
	});

	test('the size is picked on a grid with the mouse or the arrow keys (M22j AC6)', async ({
		page
	}) => {
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		const dlg = page.getByRole('dialog', { name: 'Edit card' });
		const sizes = dlg.getByRole('radiogroup', { name: 'Size' });
		await expect(sizes.getByRole('radio')).toHaveCount(16);
		await expect(sizes.getByRole('radio', { checked: true })).toHaveAccessibleName('2 × 1');
		await sizes.getByRole('radio', { name: '3 × 2' }).click();
		await expect(dlg.locator('[data-size-value]')).toHaveText('3 × 2');
		await expect(dlg.getByRole('group', { name: 'Preview' }).locator('.cell')).toHaveCSS(
			'--w',
			'3'
		);
		await page.keyboard.press('ArrowLeft');
		await expect(sizes.getByRole('radio', { checked: true })).toHaveAccessibleName('2 × 2');
		await expect(sizes.getByRole('radio', { checked: true })).toBeFocused();
		await page.keyboard.press('ArrowUp');
		await expect(dlg.locator('[data-size-value]')).toHaveText('2 × 1');
		await page.keyboard.press('ArrowUp');
		await expect(dlg.locator('[data-size-value]')).toHaveText('2 × 1');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('ArrowRight');
		await expect(dlg.locator('[data-size-value]')).toHaveText('4 × 3');
	});

	test('Apply keeps the size in the draft and Cancel leaves it alone (M22j AC7)', async ({
		page
	}) => {
		await startEditing(page);
		await handle(page, 'Sonarr').click();
		let dlg = page.getByRole('dialog', { name: 'Edit card' });
		await dlg.getByRole('radio', { name: '4 × 3' }).click();
		await dlg.getByRole('button', { name: 'Cancel' }).click();
		await handle(page, 'Sonarr').click();
		dlg = page.getByRole('dialog', { name: 'Edit card' });
		await expect(dlg.getByRole('radio', { checked: true })).toHaveAccessibleName('2 × 1');
		await dlg.getByRole('radio', { name: '4 × 3' }).click();
		await dlg.getByRole('button', { name: 'Apply' }).click();
		await handle(page, 'Sonarr').click();
		await expect(
			page.getByRole('dialog', { name: 'Edit card' }).getByRole('radio', { checked: true })
		).toHaveAccessibleName('4 × 3');
	});

	test('the clock card has a live preview too', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), /Clock/);
		const dlg = page.getByRole('dialog', { name: 'New card' });
		const preview = dlg.getByRole('group', { name: 'Preview' });
		await expect(preview.locator('.cell')).toHaveAttribute('data-type', 'clock');
		await dlg.getByLabel('Label', { exact: true }).fill('Home time');
		await expect(preview).toContainText('Home time');
	});

	test.describe('motion on', () => {
		test.use({ reducedMotion: 'no-preference' });
		test('the panel slides in on the motion tokens (M22j AC8)', async ({ page }) => {
			await startEditing(page);
			await handle(page, 'Sonarr').click();
			const dlg = page.getByRole('dialog', { name: 'Edit card' });
			await expect(dlg).toBeVisible();
			const a = await dlg.evaluate((d) => {
				const s = getComputedStyle(d);
				return { name: s.animationName, duration: s.animationDuration };
			});
			expect(a.name).toBe('panel-in');
			expect(a.duration).toBe('0.2s');
		});
	});

	test.describe('reduced motion', () => {
		test.use({ reducedMotion: 'reduce' });
		test('the panel appears at once (M22j AC8)', async ({ page }) => {
			await startEditing(page);
			await handle(page, 'Sonarr').click();
			const dlg = page.getByRole('dialog', { name: 'Edit card' });
			await expect(dlg).toBeVisible();
			expect(await dlg.evaluate((d) => getComputedStyle(d).animationDuration)).toBe('0s');
		});
	});

	test('is a full-width sheet on a narrow window', async ({ page }) => {
		await page.setViewportSize({ width: 480, height: 800 });
		await startEditing(page);
		await handle(page, 'Jellyfin').click();
		const box = (await page.getByRole('dialog', { name: 'Edit card' }).boundingBox())!;
		expect(Math.round(box.x)).toBe(0);
		expect(Math.round(box.width)).toBe(480);
		expect(Math.round(box.height)).toBe(800);
	});
});

test.describe('drag and drop with touch', () => {
	test.use({ hasTouch: true });

	test('a tap on a handle opens the card', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Sonarr').tap();
		await expect(page.getByRole('dialog', { name: 'Edit card' }).getByLabel('Label')).toHaveValue(
			'Sonarr'
		);
	});

	test('a touch drag moves a card', async ({ page, request }) => {
		await startEditing(page);
		const cdp = await page.context().newCDPSession(page);
		const a = (await handle(page, 'radarr').boundingBox())!;
		const b = (await page.getByTestId('card').first().boundingBox())!;
		const point = (x: number, y: number) => ({ touchPoints: [{ x, y, id: 1 }] });
		const ax = a.x + a.width / 2;
		const ay = a.y + a.height / 2;
		await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', ...point(ax, ay) });
		const tx = b.x + b.width * 0.15;
		const ty = b.y + b.height / 2;
		for (let i = 1; i <= 12; i++)
			await cdp.send('Input.dispatchTouchEvent', {
				type: 'touchMove',
				...point(ax + ((tx - ax) * i) / 12, ay + ((ty - ay) * i) / 12)
			});
		await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await save(page);
		expect(await serverOrder(request)).toEqual(['Media: radarr,Jellyfin,Sonarr', 'Tools: Router']);
	});
});

test.describe('keyboard', () => {
	test('space picks up, arrows move across sections, space drops', async ({ page, request }) => {
		await startEditing(page);
		const live = page.getByTestId('live');
		await handle(page, 'Sonarr').focus();
		await page.keyboard.press('Space');
		await expect(live).toHaveText(/Sonarr picked up/);
		await page.keyboard.press('ArrowLeft');
		await expect(live).toHaveText('Sonarr: position 1 of 3 in Media.');
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('ArrowRight');
		await expect(live).toHaveText('Sonarr: position 1 of 2 in Tools.');
		await expect(handle(page, 'Sonarr')).toBeFocused();
		await page.keyboard.press('Space');
		await expect(live).toHaveText('Sonarr dropped.');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await save(page);
		expect(await serverOrder(request)).toEqual(['Media: Jellyfin,radarr', 'Tools: Sonarr,Router']);
	});

	test('escape cancels and restores the position', async ({ page }) => {
		await startEditing(page);
		await handle(page, 'Jellyfin').focus();
		await page.keyboard.press('Space');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('Escape');
		await expect(page.getByTestId('live')).toHaveText(/Move cancelled/);
		await expect(page.getByTestId('card')).toHaveText([/Jellyfin/, /Sonarr/, /radarr/, /Router/]);
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	});

	test('sections move with the keyboard too', async ({ page, request }) => {
		await startEditing(page);
		await handle(page, 'Media').focus();
		await page.keyboard.press('Space');
		await page.keyboard.press('ArrowRight');
		await expect(page.getByTestId('live')).toHaveText('Media: position 2 of 2.');
		await page.keyboard.press('Space');
		await save(page);
		expect((await serverOrder(request)).map((s) => s.split(':')[0])).toEqual(['Tools', 'Media']);
	});
});

test.describe('save errors', () => {
	test('a save from elsewhere offers overwrite', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await seed(request, '{"version":1,"boards":[]}');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		const dlg = page.getByRole('alertdialog', { name: 'Someone else changed the dashboard' });
		await dlg.getByRole('button', { name: 'Overwrite' }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
		expect((await serverDoc(request)).boards.map((b) => b.slug)).toEqual(['lab', 'home']);
	});

	test('a save from elsewhere can be taken instead', async ({ page, request }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await seed(request, fixture('config.json').replace('"Lab"', '"Other lab"'));
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await page.getByRole('button', { name: 'Reload and discard my changes' }).click();
		await expect(page.getByRole('navigation', { name: 'Boards' }).getByRole('link')).toHaveText([
			'Home',
			'Other lab'
		]);
		await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
	});

	test('rejected values are shown where they belong and edit mode stays open', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Move board right' }).click();
		await page.route('**/api/config', (route) =>
			route.request().method() === 'PUT'
				? route.fulfill({
						status: 422,
						contentType: 'application/json',
						body: JSON.stringify({
							error: 'invalid_config',
							details: [{ path: 'boards[1].sections[0].cards[1].options.url', code: 'invalid_url' }]
						})
					})
				: route.continue()
		);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByTestId('save-problems')).toContainText(
			'Home › Media › Sonarr · URL: must be an http:// or https:// address'
		);
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	});
});

test.describe('section icons', () => {
	const sectionDialog = (page: Page) => page.getByRole('dialog', { name: 'Edit section' });

	test('the picker is a labelled group that works with the keyboard', async ({ page }) => {
		await startEditing(page);
		await page.getByRole('button', { name: 'Section settings' }).first().click();
		const group = sectionDialog(page).getByRole('group', { name: 'Icon' });
		await expect(group.getByRole('radio')).toHaveCount(25);
		await expect(group.getByRole('radio', { name: 'None' })).toBeChecked();
		await group.getByRole('radio', { name: 'None' }).focus();
		await page.keyboard.press('ArrowRight');
		await expect(group.getByRole('radio', { name: 'Media' })).toBeChecked();
		await expect(group.getByRole('radio', { name: 'Music' })).toBeAttached();
	});

	test('an icon shows in edit and view mode, survives a reload and None removes it', async ({
		page,
		request
	}) => {
		await startEditing(page);
		const first = page.getByTestId('section').first();
		await first.getByRole('button', { name: 'Section settings' }).click();
		await sectionDialog(page).getByRole('radio', { name: 'Music' }).check();
		await sectionDialog(page).getByRole('button', { name: 'Apply' }).click();
		await expect(first.locator('h2 svg[aria-hidden="true"]')).toHaveCount(1);
		await save(page);

		expect((await serverDoc(request)).boards[0].sections[0].icon).toBe('music');
		await page.reload();
		await expect(page.getByTestId('section').first().locator('h2 svg')).toHaveCount(1);

		await startEditing(page);
		await page
			.getByTestId('section')
			.first()
			.getByRole('button', { name: 'Section settings' })
			.click();
		await expect(sectionDialog(page).getByRole('radio', { name: 'Music' })).toBeChecked();
		await sectionDialog(page).getByRole('radio', { name: 'None' }).check();
		await sectionDialog(page).getByRole('button', { name: 'Apply' }).click();
		await save(page);

		expect((await serverDoc(request)).boards[0].sections[0]).not.toHaveProperty('icon');
		await page.reload();
		await expect(page.getByTestId('section').first().locator('h2 svg')).toHaveCount(0);
	});

	test('a section without a title shows no icon in view or edit mode', async ({
		page,
		request
	}) => {
		const doc = JSON.parse(fixture('config.json')) as Doc;
		doc.boards[0].sections[0].title = '';
		doc.boards[0].sections[0].icon = 'music';
		await seed(request, JSON.stringify(doc));

		await page.goto('/');
		await expect(page.getByTestId('section').first()).toBeVisible();
		await expect(page.locator('h2 svg')).toHaveCount(0);

		await startEditing(page);
		await expect(page.getByTestId('section').first()).toBeVisible();
		await expect(page.locator('h2 svg')).toHaveCount(0);
	});
});

test.describe('real cards in edit mode (M22k)', () => {
	const card = (page: Page, text: string) => page.getByTestId('card').filter({ hasText: text });

	test('a saved card shows its real body, dimmed and inert, and a click does not navigate (AC1)', async ({
		page
	}) => {
		await startEditing(page);
		const sonarr = card(page, 'Sonarr');
		// The body of the dashboard: the link card's own markup, with its icon and label.
		const body = sonarr.locator('a.card-face.link');
		await expect(body).toHaveAttribute('href', 'http://sonarr.home.lan');
		await expect(body).toContainText('📺');
		await expect(sonarr.locator('[inert]')).toHaveCount(1);
		expect(
			await sonarr.locator('[inert]').evaluate((e) => +getComputedStyle(e).opacity)
		).toBeLessThan(1);
		const url = page.url();
		await sonarr.click({ position: { x: 60, y: 30 } });
		expect(page.url()).toBe(url);
		await expect(page.getByRole('dialog', { name: 'Edit card' })).toBeVisible();
	});

	test('a new card and an embed show a placeholder, never a live body (AC2)', async ({
		page,
		request
	}) => {
		const doc = JSON.parse(fixture('config.json')) as Doc;
		(doc.boards[0].sections[0].cards as unknown[]).push({
			id: 'cEmbed',
			type: 'embed',
			w: 2,
			h: 2,
			options: { title: 'Status page', url: 'http://embed.test/status' }
		});
		await seed(request, JSON.stringify(doc));
		await startEditing(page);
		const embed = card(page, 'Status page');
		await expect(embed.getByTestId('card-placeholder')).toBeVisible();
		await expect(page.locator('iframe')).toHaveCount(0);

		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await pickCard(page.getByRole('dialog', { name: 'What kind of card?' }), /Link/);
		const dlg = page.getByRole('dialog', { name: 'New card' });
		await dlg.getByLabel('Label').fill('Fresh');
		await dlg.getByLabel('URL', { exact: true }).fill('https://fresh.lan');
		await dlg.getByRole('button', { name: 'Apply' }).click();
		const fresh = card(page, 'Fresh');
		await expect(fresh.getByTestId('card-placeholder')).toBeVisible();
		await expect(fresh.locator('a')).toHaveCount(0);
		// A saved card has none.
		await expect(card(page, 'Sonarr').getByTestId('card-placeholder')).toHaveCount(0);
	});

	test('editing makes no card data request; leaving resumes updates (AC3)', async ({
		page,
		request
	}) => {
		const doc = JSON.parse(fixture('config.json')) as Doc;
		(doc.boards[0].sections[0].cards[0].options as Record<string, unknown>).status = true;
		await seed(request, JSON.stringify(doc));
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Jellyfin' })).toBeVisible();
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		const log: string[] = [];
		page.on('request', (r) => {
			if (/\/api\/(status|values|cards)/.test(r.url())) log.push(r.url());
		});
		await expect(card(page, 'Jellyfin').locator('[inert]')).toHaveCount(1);
		await page.waitForTimeout(1500);
		expect(log).toEqual([]);
		await page.getByRole('button', { name: 'Cancel', exact: true }).click();
		await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
		await expect.poll(() => log.length).toBeGreaterThan(0);
	});

	test('editing loads no cover or snapshot from /api/cards/*/image (AC3)', async ({
		page,
		request
	}) => {
		const T = 'a1b2c3d4e5f60718293a4b5c6d7e8f90';
		const conn = (id: string, integration: string) => ({
			id,
			integration,
			name: id,
			options: { url: 'http://127.0.0.1:9' }
		});
		await seed(
			request,
			JSON.stringify({
				version: SCHEMA_VERSION,
				connections: [conn('k1', 'jellyfin'), conn('k2', 'frigate')],
				boards: [
					{
						id: 'bHome',
						slug: 'home',
						title: 'Home',
						sections: [
							{
								id: 's1',
								title: 'Media',
								span: 4,
								cards: [
									{
										id: 'cPosters',
										type: 'jellyfin.latest-posters',
										w: 4,
										h: 2,
										options: { connection: 'k1' }
									},
									{
										id: 'cCam',
										type: 'frigate.camera',
										w: 2,
										h: 2,
										options: { connection: 'k2', camera: 'front_door' }
									}
								]
							}
						]
					}
				]
			})
		);
		const values: Record<string, unknown> = {
			cPosters: { items: [{ title: 'Lantern', shape: 'poster', image: `card-image:${T}` }] },
			cCam: { target: T }
		};
		const images: string[] = [];
		await page.route('**/api/values**', (route) => {
			const ids = new URL(route.request().url()).searchParams.get('cards')?.split(',') ?? [];
			return route.fulfill({
				json: Object.fromEntries(
					ids
						.filter((id) => id in values)
						.map((id) => [
							id,
							{ value: { data: values[id] }, fetchedAt: new Date().toISOString(), error: null }
						])
				)
			});
		});
		await page.route('**/api/cards/*/image**', (route) => {
			images.push(route.request().url());
			return route.fulfill({ status: 200, contentType: 'image/png', body: Buffer.alloc(0) });
		});
		await page.goto('/');
		// On the dashboard the cover does load.
		await expect.poll(() => images.length).toBeGreaterThan(0);
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		await expect(card(page, 'Lantern').locator('[inert]')).toHaveCount(1);
		images.length = 0;
		await page.waitForTimeout(1500);
		await expect(page.locator('img[src*="/api/cards/"]')).toHaveCount(0);
		// The editor preview of a saved posters card loads none either.
		await page.getByRole('button', { name: /^Edit Jellyfin/ }).click({ force: true });
		await expect(page.getByRole('dialog', { name: 'Edit card' })).toBeVisible();
		await page.waitForTimeout(1000);
		expect(images).toEqual([]);
	});

	test('pointing at or focusing a card shows Edit, Duplicate and Delete named with its title (AC4)', async ({
		page
	}) => {
		await startEditing(page);
		const sonarr = card(page, 'Sonarr');
		const actions = sonarr.getByRole('group', { name: 'Actions for Sonarr' });
		await expect(actions).toHaveCSS('opacity', '0');
		await sonarr.hover();
		await expect(actions).toHaveCSS('opacity', '1');
		for (const verb of ['Edit', 'Duplicate', 'Delete'])
			await expect(
				sonarr.getByRole('button', { name: `${verb} Sonarr`, exact: true })
			).toBeVisible();

		// Tab order: the move handle, then Edit, Duplicate, Delete.
		await page.mouse.move(0, 0);
		await expect(actions).toHaveCSS('opacity', '0');
		await handle(page, 'Sonarr').focus();
		await page.keyboard.press('Tab');
		await expect(sonarr.getByRole('button', { name: 'Edit Sonarr' })).toBeFocused();
		await expect(actions).toHaveCSS('opacity', '1');
		await page.keyboard.press('Tab');
		await expect(sonarr.getByRole('button', { name: 'Duplicate Sonarr' })).toBeFocused();
		await page.keyboard.press('Tab');
		await expect(sonarr.getByRole('button', { name: 'Delete Sonarr' })).toBeFocused();

		await sonarr.getByRole('button', { name: 'Edit Sonarr' }).click();
		await expect(page.getByRole('dialog', { name: 'Edit card' })).toBeVisible();
		await page.keyboard.press('Escape');
		page.once('dialog', (d) => void d.accept());
		await sonarr.getByRole('button', { name: 'Delete Sonarr' }).click({ force: true });
		await expect(card(page, 'Sonarr')).toHaveCount(0);
	});

	test('Delete moves focus to the next card, else the previous, else Add card, and announces it', async ({
		page
	}) => {
		await startEditing(page);
		const live = page.getByTestId('live');
		const del = async (title: string) => {
			page.once('dialog', (d) => void d.accept());
			const b = card(page, title).getByRole('button', { name: `Delete ${title}`, exact: true });
			await b.focus();
			await page.keyboard.press('Enter');
		};
		await del('Sonarr');
		await expect(handle(page, 'radarr')).toBeFocused();
		await expect(live).toHaveText('Deleted "Sonarr".');
		await del('radarr');
		await expect(handle(page, 'Jellyfin')).toBeFocused();
		await del('Jellyfin');
		await expect(page.getByRole('button', { name: '+ Add card' }).first()).toBeFocused();
	});

	test('actions show when focus is on the move handle (cell focus-within)', async ({ page }) => {
		await startEditing(page);
		await page.mouse.move(0, 0);
		const actions = card(page, 'Sonarr').getByRole('group', { name: 'Actions for Sonarr' });
		await expect(actions).toHaveCSS('opacity', '0');
		await handle(page, 'Sonarr').focus();
		await expect(actions).toHaveCSS('opacity', '1');
	});

	for (const width of [375, 1440]) {
		test(`handle and actions stay inside every card at ${width}px`, async ({ page }) => {
			await page.setViewportSize({ width, height: 900 });
			await startEditing(page);
			const cards = page.getByTestId('card');
			const n = await cards.count();
			for (let i = 0; i < n; i++) {
				const c = cards.nth(i);
				await c.hover();
				const box = (await c.boundingBox())!;
				for (const part of [c.locator('.handle'), c.locator('.actions')]) {
					const b = (await part.boundingBox())!;
					expect(b.x).toBeGreaterThanOrEqual(Math.max(0, box.x - 0.5));
					expect(b.x + b.width).toBeLessThanOrEqual(Math.min(width, box.x + box.width) + 0.5);
					expect(b.y).toBeGreaterThanOrEqual(box.y - 0.5);
					expect(b.y + b.height).toBeLessThanOrEqual(box.y + box.height + 0.5);
				}
			}
		});
	}

	test('Duplicate adds the copy after the card, focuses it and announces it (AC6)', async ({
		page,
		request
	}) => {
		await startEditing(page);
		const live = page.getByTestId('live');
		await card(page, 'Sonarr').getByRole('button', { name: 'Duplicate Sonarr' }).click();
		await expect(card(page, 'Sonarr')).toHaveCount(2);
		await expect(live).toHaveText('Duplicated "Sonarr": position 3 of 4 in Media.');
		await expect(handle(page, 'Sonarr').nth(1)).toBeFocused();
		// The copy moves with the keyboard like any card.
		await page.keyboard.press('Space');
		await page.keyboard.press('ArrowLeft');
		await page.keyboard.press('ArrowLeft');
		await page.keyboard.press('Space');
		await expect(live).toHaveText('Sonarr dropped.');
		await save(page);
		expect(await serverOrder(request)).toEqual([
			'Media: Sonarr,Jellyfin,Sonarr,radarr',
			'Tools: Router'
		]);
	});

	test('a real card is dragged with the mouse (AC6)', async ({ page, request }) => {
		await startEditing(page);
		await mouseDrag(page, handle(page, 'radarr'), card(page, 'Jellyfin'), 0.15, 0.5);
		await save(page);
		expect(await serverOrder(request)).toEqual(['Media: radarr,Jellyfin,Sonarr', 'Tools: Router']);
	});

	test.describe('reorder motion', () => {
		const reorder = async (page: Page) => {
			await startEditing(page);
			await handle(page, 'Sonarr').focus();
			await page.keyboard.press('Space');
			await page.keyboard.press('ArrowLeft');
			// Svelte's flip runs on the next frame: sample for a short while.
			return page.evaluate(
				() =>
					new Promise<number[]>((done) => {
						const seen = new Set<number>();
						const t0 = performance.now();
						const tick = () => {
							for (const a of document.getAnimations()) {
								const d = Number(a.effect?.getTiming().duration ?? 0);
								if (d > 0) seen.add(d);
							}
							if (performance.now() - t0 < 400) requestAnimationFrame(tick);
							else done([...seen]);
						};
						tick();
					})
			);
		};
		test.describe('motion on', () => {
			test.use({ reducedMotion: 'no-preference' });
			test('the cards slide on the base token (AC7)', async ({ page }) => {
				expect(await reorder(page)).toContain(200);
			});
		});
		test.describe('reduced motion', () => {
			test.use({ reducedMotion: 'reduce' });
			test('the cards jump at once (AC7)', async ({ page }) => {
				expect(await reorder(page)).toEqual([]);
			});
		});
	});

	test.describe('without hover', () => {
		test.use({ hasTouch: true, isMobile: true });
		test('the actions are always visible (AC4)', async ({ page }) => {
			await startEditing(page);
			await expect(
				card(page, 'Sonarr').getByRole('group', { name: 'Actions for Sonarr' })
			).toHaveCSS('opacity', '1');
		});
	});
});
