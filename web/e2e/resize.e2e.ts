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
});
