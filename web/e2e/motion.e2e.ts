import type { APIRequestContext, Page } from '@playwright/test';
import { expect, fixture, seed, test } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// Fifteen link cards in one section: more than the 12 stagger steps.
async function seedMany(request: APIRequestContext) {
	const cards = Array.from({ length: 15 }, (_, i) => ({
		id: `c${i}`,
		type: 'link',
		w: 1,
		h: 1,
		options: { label: `Card ${i}`, url: `http://host${i}.lan` }
	}));
	const doc = JSON.parse(fixture('config.json')) as { boards: { sections: unknown[] }[] };
	doc.boards[0].sections = [{ id: 's1', title: 'Many', span: 2, cards }];
	await seed(request, JSON.stringify(doc));
}

/** What a cell computes, read in the page. */
const cellStyles = (page: Page) =>
	page.getByTestId('card').evaluateAll((els) =>
		els.map((el) => {
			const s = getComputedStyle(el.parentElement!.matches('.cell') ? el.parentElement! : el);
			return { name: s.animationName, delay: parseFloat(s.animationDelay) };
		})
	);

test.describe('motion on', () => {
	test.use({ reducedMotion: 'no-preference' });

	test.beforeEach(async ({ request }) => {
		await seedMany(request);
	});

	test('cards enter one after another, capped at 12 steps', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('link', { name: 'Card 0' })).toBeVisible();
		const cells = await cellStyles(page);
		expect(cells).toHaveLength(15);
		for (const c of cells) expect(c.name).not.toBe('none');
		expect(cells[5].delay).toBeGreaterThan(cells[1].delay);
		expect(cells[14].delay).toBeCloseTo(cells[12].delay, 5);
		expect(cells[12].delay).toBeGreaterThan(cells[11].delay);
		expect(cells[13].delay).toBe(cells[12].delay);
	});

	test('edit mode cells do not enter', async ({ page }) => {
		await page.goto('/');
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		for (const c of await cellStyles(page)) expect(c.name).toBe('none');
	});

	test('a link card lifts under the pointer', async ({ page }) => {
		await page.goto('/');
		const link = page.getByRole('link', { name: 'Card 3' });
		await expect(link).toBeVisible();
		// Let the entrance finish so it does not mix with the hover.
		await page.waitForTimeout(1200);
		const before = await link.evaluate((el) => getComputedStyle(el).transform);
		await link.hover();
		await expect.poll(() => link.evaluate((el) => getComputedStyle(el).transform)).not.toBe(before);
	});

	test('a card that is not a link does not move', async ({ page, request }) => {
		const doc = JSON.parse(fixture('config.json')) as { boards: { sections: unknown[] }[] };
		doc.boards[0].sections = [
			{
				id: 's1',
				title: '',
				span: 1,
				cards: [{ id: 'n1', type: 'note', w: 2, h: 1, options: { text: 'Just a note' } }]
			}
		];
		await seed(request, JSON.stringify(doc));
		await page.goto('/');
		const note = page.getByText('Just a note');
		await expect(note).toBeVisible();
		await page.waitForTimeout(1200);
		const card = page.getByTestId('card');
		const before = await card.evaluate((el) => getComputedStyle(el.firstElementChild!).transform);
		await note.hover();
		await page.waitForTimeout(400);
		expect(await card.evaluate((el) => getComputedStyle(el.firstElementChild!).transform)).toBe(
			before
		);
	});

	test('a dialog and its backdrop enter with --motion-base', async ({ page }) => {
		await page.goto('/');
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await page.getByRole('button', { name: '+ Add section' }).click();
		const dlg = page.getByRole('dialog', { name: 'New section' });
		await expect(dlg).toBeVisible();
		const [own, backdrop] = await dlg.evaluate((el) => {
			const read = (s: CSSStyleDeclaration) => [s.animationName, s.animationDuration];
			return [read(getComputedStyle(el)), read(getComputedStyle(el, '::backdrop'))];
		});
		expect(own[0]).not.toBe('none');
		expect(own[1]).toBe('0.2s');
		expect(backdrop[0]).not.toBe('none');
		expect(backdrop[1]).toBe('0.2s');
	});

	test('keyboard move still ends in place and the cards between animate', async ({
		page,
		request
	}) => {
		await page.goto('/');
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
		await page.getByRole('button', { name: 'Move Card 0', exact: true }).focus();
		await page.keyboard.press('Space');
		await page.keyboard.press('ArrowRight');
		await page.keyboard.press('ArrowRight');
		const moving = await page
			.getByTestId('card')
			.evaluateAll((els) => els.slice(0, 3).some((el) => el.getAnimations().length > 0));
		expect(moving).toBe(true);
		await page.keyboard.press('Space');
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
		const doc = (await (await request.get('/api/config')).json()) as {
			boards: { sections: { cards: { options: { label: string } }[] }[] }[];
		};
		expect(doc.boards[0].sections[0].cards.slice(0, 3).map((c) => c.options.label)).toEqual([
			'Card 1',
			'Card 2',
			'Card 0'
		]);
	});
});

test.describe('reduced motion', () => {
	test.use({ reducedMotion: 'reduce' });

	test('card entrance and the link lift last 0s', async ({ page, request }) => {
		await seedMany(request);
		await page.goto('/');
		const link = page.getByRole('link', { name: 'Card 0' });
		await expect(link).toBeVisible();
		const cell = page.getByTestId('card').first();
		expect(await cell.evaluate((el) => getComputedStyle(el).animationDuration)).toBe('0s');
		expect(await link.evaluate((el) => getComputedStyle(el).transitionDuration)).toMatch(/^0s/);
	});
});
