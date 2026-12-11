import type { APIRequestContext, Page } from '@playwright/test';
import { expect, seed, test, SCHEMA_VERSION } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

const link = (id: string, label: string, w: number, h: number) => ({
	id,
	type: 'link',
	w,
	h,
	options: { label, url: `http://${id}.home.lan` }
});

test.beforeEach(async ({ request }) => {
	await seed(
		request,
		JSON.stringify({
			version: SCHEMA_VERSION,
			boards: [
				{
					id: 'bHome',
					slug: 'home',
					title: 'Home',
					sections: [
						{ id: 's1', title: 'Grid', span: 2, cards: [link('cA', 'Alpha', 1, 1)] },
						{
							id: 's2',
							title: 'Rows',
							span: 2,
							layout: 'list',
							cards: [link('cB', 'Beta', 1, 1)]
						}
					]
				}
			]
		})
	);
});

async function edit(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

async function serverDoc(request: APIRequestContext) {
	const doc = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { span: number; cards: { w: number; h: number }[] }[] }[];
	};
	return doc.boards[0].sections;
}

/** Drags a handle by (dx, dy) pixels from its centre; returns the outline while held. */
async function drag(page: Page, name: string, dx: number, dy: number, release = true) {
	const box = (await page.getByRole('button', { name, exact: true }).boundingBox())!;
	const x = box.x + box.width / 2;
	const y = box.y + box.height / 2;
	await page.mouse.move(x, y);
	await page.mouse.down();
	await page.mouse.move(x + dx / 2, y + dy / 2, { steps: 4 });
	await page.mouse.move(x + dx, y + dy, { steps: 4 });
	if (release) await page.mouse.up();
}

test.describe('resize by dragging (M22o)', () => {
	test('dragging a card corner shows the snapped outline and stores w x h (AC2)', async ({
		page,
		request
	}) => {
		await edit(page);
		const card = page.getByTestId('card').first();
		const w = (await card.boundingBox())!.width;
		await drag(page, 'Resize Alpha', w * 1.1, 130, false);
		const outline = page.getByTestId('resize-outline');
		await expect(outline).toBeVisible();
		const size = (await outline.getAttribute('data-size'))!;
		expect(size).toMatch(/^[2-4]x[2-4]$/);
		await page.mouse.up();
		await expect(outline).toHaveCount(0);
		await save(page);
		const [grid] = await serverDoc(request);
		expect(`${grid.cards[0].w}x${grid.cards[0].h}`).toBe(size);
	});

	test('a card never goes past its limits (AC2)', async ({ page, request }) => {
		await edit(page);
		await drag(page, 'Resize Alpha', 1000, 600, false);
		await expect(page.getByTestId('resize-outline')).toHaveAttribute('data-size', '4x4');
		await page.mouse.up();
		await drag(page, 'Resize Alpha', -300, -250, false);
		await expect(page.getByTestId('resize-outline')).toHaveAttribute('data-size', '1x1');
		await page.mouse.up();
		await drag(page, 'Resize Alpha', 1000, 600);
		await save(page);
		const [grid] = await serverDoc(request);
		expect([grid.cards[0].w, grid.cards[0].h]).toEqual([4, 4]);
	});

	test('dragging a section corner sideways changes its span (AC3)', async ({ page, request }) => {
		await edit(page);
		const section = page.getByTestId('section').first();
		const w = (await section.boundingBox())!.width;
		// Two columns wide now; half the section more is one more column.
		await drag(page, 'Resize Grid', w / 2, 200, false);
		await expect(page.getByTestId('resize-outline')).toHaveAttribute('data-size', '3x1');
		await page.mouse.up();
		await save(page);
		const sections = await serverDoc(request);
		expect(sections[0].span).toBe(3);
	});

	test('a list section keeps its cards without a handle; sections still have one (AC4)', async ({
		page
	}) => {
		await edit(page);
		await expect(page.getByRole('button', { name: 'Resize Alpha', exact: true })).toHaveCount(1);
		await expect(page.getByRole('button', { name: 'Resize Beta', exact: true })).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Resize Rows', exact: true })).toHaveCount(1);
	});

	test('the resize handle overlaps neither the move handle nor the actions (AC2)', async ({
		page
	}) => {
		await edit(page);
		await page.getByTestId('card').first().hover();
		const r = (await page
			.getByRole('button', { name: 'Resize Alpha', exact: true })
			.boundingBox())!;
		const others = [
			page.getByRole('button', { name: 'Move Alpha', exact: true }),
			page.getByRole('button', { name: 'Edit Alpha', exact: true }),
			page.getByRole('button', { name: 'Duplicate Alpha', exact: true }),
			page.getByRole('button', { name: 'Delete Alpha', exact: true })
		];
		for (const o of others) {
			const b = (await o.boundingBox())!;
			const apart =
				r.x + r.width <= b.x ||
				b.x + b.width <= r.x ||
				r.y + r.height <= b.y ||
				b.y + b.height <= r.y;
			expect(apart, (await o.getAttribute('aria-label')) ?? undefined).toBe(true);
		}
	});

	test('the resize handle starts no move and the move handle starts no resize (AC7 part)', async ({
		page
	}) => {
		await edit(page);
		await drag(page, 'Resize Alpha', 0, 0, false);
		await expect(page.getByTestId('card').first()).not.toHaveClass(/dragging/);
		await page.mouse.up();
		const box = (await page
			.getByRole('button', { name: 'Move Alpha', exact: true })
			.boundingBox())!;
		await page.mouse.move(box.x + 10, box.y + 10);
		await page.mouse.down();
		await page.mouse.move(box.x + 60, box.y + 60, { steps: 4 });
		await expect(page.getByTestId('resize-outline')).toHaveCount(0);
		await page.mouse.up();
	});

	test('arrow keys on the focused handle resize by one unit and announce it (AC5)', async ({
		page,
		request
	}) => {
		await edit(page);
		const live = page.getByTestId('live');
		const card = page.getByRole('button', { name: 'Resize Alpha', exact: true });
		await card.focus();
		await page.keyboard.press('ArrowRight');
		await expect(live).toContainText('2 × 1');
		await page.keyboard.press('ArrowDown');
		await expect(live).toContainText('2 × 2');
		await page.keyboard.press('ArrowLeft');
		await page.keyboard.press('ArrowLeft');
		await page.keyboard.press('ArrowLeft');
		await expect(live).toContainText('1 × 2');
		const section = page.getByRole('button', { name: 'Resize Grid', exact: true });
		await section.focus();
		await page.keyboard.press('ArrowRight');
		await expect(live).toContainText('3 columns');
		await page.keyboard.press('ArrowDown');
		await expect(live).toContainText('3 columns');
		await save(page);
		const [grid] = await serverDoc(request);
		expect([grid.span, grid.cards[0].w, grid.cards[0].h]).toEqual([3, 1, 2]);
	});

	test('Escape during a drag puts the original size back (AC6)', async ({ page }) => {
		await edit(page);
		const card = page.getByTestId('card').first();
		const before = (await card.boundingBox())!;
		await drag(page, 'Resize Alpha', before.width * 1.2, 200, false);
		await expect(page.getByTestId('resize-outline')).toBeVisible();
		await page.keyboard.press('Escape');
		await expect(page.getByTestId('resize-outline')).toHaveCount(0);
		await page.mouse.up();
		await expect(page.getByTestId('resize-outline')).toHaveCount(0);
		const after = (await card.boundingBox())!;
		expect([after.width, after.height]).toEqual([before.width, before.height]);
	});

	test('the targets are at least 24 px (WCAG 2.2 target size)', async ({ page }) => {
		await edit(page);
		await page.getByTestId('card').first().hover();
		for (const name of ['Resize Alpha', 'Move Alpha', 'Edit Alpha', 'Delete Alpha']) {
			const b = (await page.getByRole('button', { name, exact: true }).boundingBox())!;
			expect(b.width, name).toBeGreaterThanOrEqual(24);
			expect(b.height, name).toBeGreaterThanOrEqual(24);
		}
		for (const name of ['Move Grid', 'Section settings', 'Resize Grid']) {
			const b = (await page.getByRole('button', { name, exact: true }).first().boundingBox())!;
			expect(b.width, name).toBeGreaterThanOrEqual(24);
			expect(b.height, name).toBeGreaterThanOrEqual(24);
		}
	});

	test.describe('narrow screen (2 columns)', () => {
		test.use({ viewport: { width: 800, height: 900 } });

		test.beforeEach(async ({ request }) => {
			await seed(
				request,
				JSON.stringify({
					version: SCHEMA_VERSION,
					boards: [
						{
							id: 'bHome',
							slug: 'home',
							title: 'Home',
							sections: [{ id: 's1', title: 'Grid', span: 4, cards: [link('cA', 'Alpha', 1, 1)] }]
						}
					]
				})
			);
		});

		test('resizing works on the visible columns and clamps there', async ({ page, request }) => {
			await edit(page);
			const section = page.getByTestId('section').first();
			const w = (await section.boundingBox())!.width;
			const outline = page.getByTestId('resize-outline');
			// Starts at the visible width (2 columns), not the saved span of 4.
			await drag(page, 'Resize Grid', 0, 0, false);
			await expect(outline).toHaveAttribute('data-size', '2x1');
			expect(Math.abs((await outline.boundingBox())!.width - w)).toBeLessThan(2);
			await page.mouse.up();
			// One column to the left changes the visible width at once.
			await drag(page, 'Resize Grid', -w / 2, 0, false);
			await expect(outline).toHaveAttribute('data-size', '1x1');
			expect((await outline.boundingBox())!.width).toBeLessThan(w * 0.75);
			await page.mouse.up();
			// Arrow keys clamp at the visible column count.
			const handle = page.getByRole('button', { name: 'Resize Grid', exact: true });
			await handle.focus();
			await page.keyboard.press('ArrowRight');
			await expect(page.getByTestId('live')).toContainText('2 columns');
			await page.keyboard.press('ArrowRight');
			await expect(page.getByTestId('live')).toContainText('2 columns');
			await save(page);
			expect((await serverDoc(request))[0].span).toBe(2);
		});
	});

	test.describe('motion', () => {
		const duration = async (page: Page) => {
			await edit(page);
			await drag(page, 'Resize Alpha', 200, 100, false);
			return page
				.getByTestId('resize-outline')
				.evaluate((el) => getComputedStyle(el).transitionDuration);
		};

		test.describe('on', () => {
			test.use({ reducedMotion: 'no-preference' });
			test('the outline animates with the motion tokens (AC8)', async ({ page }) => {
				expect(await duration(page)).toBe('0.12s, 0.12s');
				await page.mouse.up();
			});
		});

		test.describe('reduced', () => {
			test.use({ reducedMotion: 'reduce' });
			test('the outline jumps at once (AC8)', async ({ page }) => {
				expect(await duration(page)).toBe('0s, 0s');
				await page.mouse.up();
			});
		});
	});

	test.describe('touch', () => {
		test.use({ hasTouch: true });

		test('a touch drag on the handle resizes the card (AC7)', async ({ page, request }) => {
			await edit(page);
			const box = (await page
				.getByRole('button', { name: 'Resize Alpha', exact: true })
				.boundingBox())!;
			const cell = (await page.getByTestId('card').first().boundingBox())!;
			const x = box.x + box.width / 2;
			const y = box.y + box.height / 2;
			const cdp = await page.context().newCDPSession(page);
			const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', px: number, py: number) =>
				cdp.send('Input.dispatchTouchEvent', {
					type,
					touchPoints: type === 'touchEnd' ? [] : [{ x: px, y: py }]
				});
			await touch('touchStart', x, y);
			await touch('touchMove', x + cell.width / 2, y + 60);
			await touch('touchMove', x + cell.width * 1.2, y + 150);
			await expect(page.getByTestId('resize-outline')).toBeVisible();
			await expect(page.getByTestId('card').first()).not.toHaveClass(/dragging/);
			await touch('touchEnd', 0, 0);
			await expect(page.getByTestId('resize-outline')).toHaveCount(0);
			await save(page);
			const [grid] = await serverDoc(request);
			expect(grid.cards[0].w).toBeGreaterThanOrEqual(2);
			expect(grid.cards[0].h).toBeGreaterThanOrEqual(2);
		});
	});
});
