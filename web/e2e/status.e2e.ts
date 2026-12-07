import { expect, fixture, SCHEMA_VERSION, seed, test } from './helpers';
import { origin } from './server';

test.use({ locale: 'en-US' });

// Status checks only ever go to the local e2e server: its own health
// endpoint (up) and a closed local port (down). Never the real network.
const UP_URL = `${origin}/api/health`;
const DOWN_URL = 'http://127.0.0.1:1/';

test.beforeEach(async ({ request }) => {
	const doc = JSON.parse(fixture('config.json')) as {
		boards: { sections: { cards: { options: Record<string, unknown> }[] }[] }[];
	};
	const [media, tools] = doc.boards[0].sections;
	Object.assign(media.cards[0].options, { url: UP_URL, status: true }); // Jellyfin
	Object.assign(tools.cards[0].options, { url: DOWN_URL, status: true }); // Router
	await seed(request, JSON.stringify(doc));
});

test('cards with a status check show a dot', async ({ page }) => {
	const statusCalls: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/status')) statusCalls.push(r.url());
	});
	await page.goto('/');
	const jelly = page.getByRole('link', { name: /Jellyfin/ });
	await expect(jelly.getByTestId('status')).toHaveAttribute('aria-label', /^Online, \d+ ms$/, {
		timeout: 10_000
	});
	await expect(page.getByRole('link', { name: /Router/ }).getByTestId('status')).toHaveAttribute(
		'aria-label',
		'Offline',
		{ timeout: 10_000 }
	);
	await expect(page.getByRole('link', { name: /Sonarr/ }).getByTestId('status')).toHaveCount(0);
	// One request for the board, by card id only.
	expect(statusCalls).toHaveLength(1);
	expect(statusCalls[0]).not.toContain('127.0.0.1%3A1');
	expect(new URL(statusCalls[0]).searchParams.get('cards')?.split(',').sort()).toEqual([
		'cJelly',
		'cRouter'
	]);
});

test('the card form turns the check and the TLS option on', async ({ page, request }) => {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Sonarr', exact: true }).click();
	const dlg = page.getByRole('dialog', { name: 'Edit card' });
	await expect(dlg.getByLabel('Skip TLS certificate verification')).toHaveCount(0);
	await dlg.getByLabel('Show if the service is online').check();
	await dlg.getByLabel('Skip TLS certificate verification').check();
	await expect(dlg).toContainText('Only for your own services with a self-signed certificate');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);

	const doc = (await (await request.get('/api/config')).json()) as {
		version: number;
		boards: { sections: { cards: { options: Record<string, unknown> }[] }[] }[];
	};
	expect(doc.version).toBe(SCHEMA_VERSION);
	expect(doc.boards[0].sections[0].cards[1].options).toMatchObject({
		label: 'Sonarr',
		status: true,
		insecureTls: true
	});
});
