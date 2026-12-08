import type { APIRequestContext, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// 2026-03-08 14:05:09 UTC, a Sunday.
const NOW = new Date('2026-03-08T14:05:09Z');

interface TestCard {
	id: string;
	type: string;
	w?: number;
	h?: number;
	options: Record<string, unknown>;
}

function doc(cards: TestCard[]): string {
	return JSON.stringify({
		version: SCHEMA_VERSION,
		boards: [
			{
				id: 'b1',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 's1',
						title: 'Widgets',
						span: 4,
						cards: cards.map((c) => ({ w: 2, h: 1, ...c }))
					}
				]
			}
		]
	});
}

async function serverCards(request: APIRequestContext): Promise<TestCard[]> {
	const body = (await (await request.get('/api/config')).json()) as {
		boards: { sections: { cards: TestCard[] }[] }[];
	};
	return body.boards[0].sections[0].cards;
}

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function pickType(page: Page, name: RegExp) {
	await page.getByRole('button', { name: '+ Add card' }).first().click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name })
		.click();
}

test('clock shows the time of its zone and moves on without reloading (AC4)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'cMad',
				type: 'clock',
				options: { timeZone: 'Europe/Madrid', hour: '24', label: 'Madrid' }
			},
			{
				id: 'cTok',
				type: 'clock',
				options: { timeZone: 'Asia/Tokyo', hour: '12', showSeconds: true, showDate: false }
			}
		])
	);
	await page.clock.install({ time: NOW });
	await page.goto('/');
	const madrid = page.getByTestId('clock').nth(0);
	const tokyo = page.getByTestId('clock').nth(1);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:05');
	await expect(madrid.getByTestId('clock-date')).toHaveText('Sunday, March 8');
	await expect(madrid).toContainText('Madrid');
	await expect(tokyo.getByTestId('clock-time')).toHaveText(/^11:05:09\sPM$/);
	await expect(tokyo.getByTestId('clock-date')).toHaveCount(0);

	await page.clock.runFor(2000);
	await expect(tokyo.getByTestId('clock-time')).toHaveText(/^11:05:11\sPM$/);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:05');
	await page.clock.runFor(60_000);
	await expect(madrid.getByTestId('clock-time')).toHaveText('15:06');
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the clock follows the interface language', async ({ page, request }) => {
		await seed(request, doc([{ id: 'c1', type: 'clock', options: { timeZone: 'UTC' } }]));
		await page.clock.install({ time: NOW });
		await page.goto('/');
		await expect(page.getByTestId('clock-date')).toHaveText(/domingo, 8 de marzo/);
	});
});

test('a saved zone the browser does not know shows an error, not a broken board (AC5)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{ id: 'bad', type: 'clock', options: { timeZone: 'Mars/Olympus' } },
			{ id: 'n1', type: 'note', options: { text: 'Still here' } }
		])
	);
	await page.goto('/');
	await expect(page.getByTestId('clock-error')).toHaveText('Unknown time zone: Mars/Olympus');
	await expect(page.getByTestId('note-text')).toHaveText('Still here');
});

test('the form refuses a time zone the browser does not know (AC5)', async ({ page, request }) => {
	await seed(request, doc([]));
	await startEditing(page);
	await pickType(page, /Clock and date/);
	const dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByLabel('Time zone').fill('Mars/Olympus');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('This browser does not know that time zone.')).toBeVisible();
	await dlg.getByLabel('Time zone').fill('Europe Madrid');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('invalid format')).toBeVisible();
	await dlg.getByLabel('Time zone').fill('Europe/Madrid');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg).toHaveCount(0);
});

test('a note is plain text with its line breaks, never HTML (AC6)', async ({ page, request }) => {
	const text = '<img src=x onerror="window.__pwned=1">\nsecond <b>line</b>';
	await seed(request, doc([{ id: 'n1', type: 'note', options: { title: 'Todo', text } }]));
	await page.goto('/');
	const note = page.getByTestId('note');
	await expect(note.getByTestId('note-text')).toHaveText(text);
	await expect(note).toContainText('Todo');
	await expect(note.locator('img, b')).toHaveCount(0);
	await expect(note.getByTestId('note-text')).toHaveCSS('white-space', 'pre-wrap');
	expect(await page.evaluate(() => (window as { __pwned?: number }).__pwned)).toBeUndefined();
});

test('a long note scrolls inside its card (AC6)', async ({ page, request }) => {
	const text = Array.from({ length: 60 }, (_, i) => `line ${i + 1}`).join('\n');
	await seed(request, doc([{ id: 'n1', type: 'note', h: 2, options: { text } }]));
	await page.goto('/');
	const p = page.getByTestId('note-text');
	const sizes = await p.evaluate((el) => ({ client: el.clientHeight, scroll: el.scrollHeight }));
	expect(sizes.scroll).toBeGreaterThan(sizes.client);
	await expect(page.getByTestId('note')).toBeInViewport();
	const card = await page.getByTestId('card').boundingBox();
	expect(card!.height).toBeLessThan(400);
});

test('both types are added, edited and removed in edit mode, with no value request (AC7)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await startEditing(page);

	await pickType(page, /Clock and date/);
	let dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByLabel('Time zone').fill('Europe/Madrid');
	await dlg.getByLabel('Hour format').selectOption('24');
	await dlg.getByLabel('Show the date').uncheck();
	await dlg.getByLabel('Show seconds').check();
	await dlg.getByLabel('Label').fill('Spain');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await pickType(page, /^Note/);
	dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toBeVisible();
	await dlg.getByLabel('Title').fill('Reminder');
	await dlg.getByLabel('Text').fill('Buy milk\nCall mum');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{
			type: 'clock',
			options: {
				timeZone: 'Europe/Madrid',
				hour: '24',
				showDate: false,
				showSeconds: true,
				label: 'Spain'
			}
		},
		{ type: 'note', options: { title: 'Reminder', text: 'Buy milk\nCall mum' } }
	]);
	await expect(page.getByTestId('clock-time')).toBeVisible();
	await expect(page.getByTestId('note-text')).toHaveText('Buy milk\nCall mum');

	// Edit both.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Spain', exact: true }).first().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Time zone')).toHaveValue('Europe/Madrid');
	await dlg.getByLabel('Time zone').fill('Asia/Tokyo');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Reminder', exact: true }).first().click();
	dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Text')).toHaveValue('Buy milk\nCall mum');
	await dlg.getByLabel('Text').fill('Done');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{ type: 'clock', options: { timeZone: 'Asia/Tokyo' } },
		{ type: 'note', options: { text: 'Done' } }
	]);

	// Remove both.
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	for (const name of ['Spain', 'Reminder']) {
		await page.getByRole('button', { name, exact: true }).first().click();
		page.once('dialog', (d) => void d.accept());
		await page
			.getByRole('dialog', { name: 'Edit card' })
			.getByRole('button', { name: 'Delete card' })
			.click();
	}
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toEqual([]);

	expect(valueRequests).toEqual([]);
});
