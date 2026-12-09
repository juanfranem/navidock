import type { APIRequestContext, Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

// 2026-12-07 10:00:00 UTC, a Monday.
const NOW = new Date('2026-12-07T10:00:00Z');

interface TestCard {
	id: string;
	type: string;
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
						cards: cards.map((c) => ({ w: 2, h: 2, ...c }))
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

test('the countdown shows the time left, ticks on the minute and ends in "Done" (AC5)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'c1',
				type: 'countdown',
				options: { title: 'Holidays', target: '2026-12-09T13:30', timeZone: 'UTC' }
			},
			{ id: 'c2', type: 'countdown', options: { target: '2026-12-01T00:00', timeZone: 'UTC' } },
			{
				id: 'c3',
				type: 'countdown',
				options: { target: '2027-01-01T00:00', timeZone: 'Mars/Olympus' }
			}
		])
	);
	await page.clock.install({ time: new Date(NOW.getTime() + 30_000) });
	await page.goto('/');
	const cards = page.getByTestId('countdown');
	await expect(cards.nth(0).getByText('Holidays')).toBeVisible();
	await expect(cards.nth(0).getByTestId('countdown-value')).toHaveText(/2 days\s*3h\s*29m/);
	await expect(cards.nth(1).getByTestId('countdown-done')).toHaveText('Done');
	await expect(cards.nth(2).getByTestId('countdown-error')).toHaveText(
		'Unknown time zone: Mars/Olympus'
	);

	await page.clock.runFor(90_000);
	await expect(cards.nth(0).getByTestId('countdown-value')).toHaveText(/2 days\s*3h\s*28m/);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the countdown follows the interface language', async ({ page, request }) => {
		await seed(
			request,
			doc([
				{ id: 'c1', type: 'countdown', options: { target: '2026-12-09T13:30', timeZone: 'UTC' } }
			])
		);
		await page.clock.install({ time: NOW });
		await page.goto('/');
		await expect(page.getByTestId('countdown-value')).toContainText('2 días');
	});
});

test('a world clock shows one row per city and moves on (AC6)', async ({ page, request }) => {
	await seed(
		request,
		doc([
			{
				id: 'c1',
				type: 'clock',
				options: {
					hour: '24',
					showDate: false,
					zones: [
						{ timeZone: 'Europe/Madrid', label: 'Home' },
						{ timeZone: 'America/Argentina/Buenos_Aires' },
						{ timeZone: 'Mars/Olympus' }
					]
				}
			}
		])
	);
	await page.clock.install({ time: NOW });
	await page.goto('/');
	const rows = page.getByTestId('clock-row');
	await expect(rows).toHaveCount(3);
	await expect(rows.nth(0)).toContainText('Home');
	await expect(rows.nth(0).getByTestId('clock-row-time')).toHaveText('11:00');
	await expect(rows.nth(1)).toContainText('Buenos Aires');
	await expect(rows.nth(1).getByTestId('clock-row-time')).toHaveText('07:00');
	await expect(rows.nth(2).getByTestId('clock-row-error')).toHaveText(
		'Unknown time zone: Mars/Olympus'
	);
	await page.clock.runFor(60_000);
	await expect(rows.nth(0).getByTestId('clock-row-time')).toHaveText('11:01');
});

test('countdown and cities are added and edited in edit mode, with no value request (AC7)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await startEditing(page);

	await page.getByRole('button', { name: '+ Add card' }).first().click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: /Countdown/ })
		.click();
	let dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toBeVisible();
	await dlg.getByLabel('Title').fill('Trip');
	await dlg.getByLabel('Date and time').fill('2027-07-01T09:30');
	await dlg.getByLabel('Time zone').fill('Mars/Olympus');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('This browser does not know that time zone.')).toBeVisible();
	await dlg.getByLabel('Time zone').fill('Europe/Madrid');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await page.getByRole('button', { name: '+ Add card' }).first().click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: /Clock and date/ })
		.click();
	dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByRole('button', { name: 'Add city' }).click();
	await dlg.getByLabel('Time zone').nth(0).fill('Asia/Tokyo');
	await dlg.getByLabel('Label', { exact: true }).nth(0).fill('Tokyo');
	await dlg.getByRole('button', { name: 'Add city' }).click();
	await dlg.getByLabel('Time zone').nth(1).fill('Europe/London');
	await dlg.getByRole('button', { name: 'Apply' }).click();

	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{
			type: 'countdown',
			options: { title: 'Trip', target: '2027-07-01T09:30', timeZone: 'Europe/Madrid' }
		},
		{
			type: 'clock',
			options: {
				zones: [{ timeZone: 'Asia/Tokyo', label: 'Tokyo' }, { timeZone: 'Europe/London' }]
			}
		}
	]);
	expect(valueRequests).toEqual([]);
});
