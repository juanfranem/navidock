import type { Page, Route } from '@playwright/test';
import { expect, SCHEMA_VERSION, test } from './helpers';

// The Connections dialog (M4d3). The server has no integration with a
// connection until M4f, so these tests answer /api/integrations, /api/config,
// /api/values and the connection routes themselves.

test.use({ locale: 'en-US', viewport: { width: 1280, height: 900 } });

const KEY = 'n3w-s3cret-key';

const catalog = {
	contract: 1,
	integrations: [
		{
			id: 'media',
			version: '1.0.0',
			contract: 1,
			connection: {
				labelKey: 'conn',
				fields: [{ key: 'url', type: 'url', labelKey: 'f.url', required: true }],
				urlField: 'url',
				insecureTls: true,
				secret: { labelKey: 'f.key', helpKey: 'f.keyHelp', in: 'header', name: 'X-Key' },
				testable: true
			},
			cards: [
				{
					type: 'media.latest',
					labelKey: 'latest',
					view: 'list',
					stat: false,
					ttlSec: 600,
					w: 2,
					h: 2,
					fields: [{ key: 'server', type: 'connection', labelKey: 'f.server', required: true }]
				}
			],
			i18n: {
				en: {
					conn: 'Media server',
					latest: 'Latest media',
					'f.url': 'Server address',
					'f.key': 'API key',
					'f.keyHelp': 'From the server settings',
					'f.server': 'Server'
				}
			}
		},
		{
			id: 'cloud',
			version: '1.0.0',
			contract: 1,
			connection: {
				labelKey: 'conn',
				fields: [],
				origin: 'https://api.cloud.example',
				insecureTls: false,
				secret: { labelKey: 'f.key', in: 'query', name: 'key' },
				testable: false
			},
			cards: [],
			i18n: { en: { conn: 'Cloud account', 'f.key': 'Account key' } }
		}
	]
};

function makeDoc() {
	return {
		version: SCHEMA_VERSION,
		connections: [
			{ id: 'k1', integration: 'media', name: 'Home media', options: { url: 'https://media.lan' } }
		],
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [
					{
						id: 'sMain',
						title: 'Main',
						span: 2,
						cards: [{ id: 'cMedia', type: 'media.latest', w: 2, h: 2, options: { server: 'k1' } }]
					}
				]
			}
		]
	};
}

interface Mock {
	/** "METHOD /path" of every config and connection request, in order. */
	log: string[];
	bodies: Record<string, unknown>;
	/** Lets a held test request answer. */
	release: () => void;
}

async function mock(
	page: Page,
	opts: {
		values?: unknown;
		secret?: Record<string, unknown>;
		test?: unknown;
		holdTest?: boolean;
		configStatus?: number;
		configError?: unknown;
		/** Status answered to secret PUT requests instead of success. */
		secretStatus?: number;
	} = {}
): Promise<Mock> {
	let doc: unknown = makeDoc();
	let etag = 1;
	let release!: () => void;
	const gate = opts.holdTest ? new Promise<void>((r) => (release = r)) : Promise.resolve();
	const m: Mock = { log: [], bodies: {}, release: () => release?.() };
	const record = (route: Route) => {
		const req = route.request();
		const key = `${req.method()} ${new URL(req.url()).pathname}`;
		m.log.push(key);
		const body = req.postData();
		if (body) m.bodies[key] = JSON.parse(body) as unknown;
	};
	await page.route('**/api/integrations', (route) => route.fulfill({ json: catalog }));
	await page.route('**/api/values*', (route) => route.fulfill({ json: opts.values ?? {} }));
	await page.route('**/api/config', async (route) => {
		const req = route.request();
		if (req.method() === 'PUT') {
			record(route);
			if (opts.configStatus)
				return route.fulfill({ status: opts.configStatus, json: opts.configError });
			doc = JSON.parse(req.postData() ?? '{}') as unknown;
			etag++;
		}
		await route.fulfill({ json: doc, headers: { ETag: `"${etag}"` } });
	});
	await page.route('**/api/connections/*/secret', async (route) => {
		const req = route.request();
		const id = new URL(req.url()).pathname.split('/')[3];
		if (req.method() === 'GET') {
			const s = opts.secret?.[id];
			return s === undefined
				? route.fulfill({ status: 404, json: { error: 'unknown_connection' } })
				: route.fulfill({ json: s });
		}
		record(route);
		if (opts.secretStatus) return route.fulfill({ status: opts.secretStatus, body: 'no' });
		if (req.method() === 'DELETE') return route.fulfill({ status: 204 });
		await route.fulfill({ json: { set: true, matches: true, updatedAt: '2026-12-07T10:00:00Z' } });
	});
	await page.route('**/api/connections/*/test', async (route) => {
		record(route);
		await gate;
		await route.fulfill({ json: opts.test ?? { ok: true } });
	});
	return m;
}

const savedKey = { k1: { set: true, matches: true, updatedAt: '2026-12-07T10:00:00Z' } };

async function startEditing(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
}

async function openConnections(page: Page) {
	await startEditing(page);
	await page
		.getByRole('toolbar', { name: 'Edit mode' })
		.getByRole('button', { name: 'Connections' })
		.click();
	return page.getByRole('dialog', { name: 'Connections' });
}

async function editK1(page: Page) {
	const list = await openConnections(page);
	await list.getByRole('button', { name: 'Edit Home media' }).click();
	return page.getByRole('dialog', { name: 'Edit connection' });
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
}

test('without integrations that use one, there is no Connections button', async ({ page }) => {
	await page.route('**/api/integrations', (route) =>
		route.fulfill({
			json: {
				contract: 1,
				integrations: catalog.integrations.map((m) => ({ ...m, connection: undefined, cards: [] }))
			}
		})
	);
	await startEditing(page);
	await expect(
		page.getByRole('toolbar', { name: 'Edit mode' }).getByRole('button', { name: 'Connections' })
	).toHaveCount(0);
});

test('lists connections and adds one for the chosen integration', async ({ page }) => {
	await mock(page, { secret: savedKey });
	const list = await openConnections(page);
	const row = list.getByTestId('connection');
	await expect(row).toHaveCount(1);
	await expect(row).toContainText('Home media');
	await expect(row).toContainText('Media server · https://media.lan');
	await expect(row).toContainText('Key saved');

	await list.getByRole('button', { name: '+ Add connection' }).click();
	const form = page.getByRole('dialog', { name: 'New connection' });
	const service = form.getByLabel('Service');
	await expect(service.getByRole('option')).toHaveText(['Media server', 'Cloud account']);
	await expect(form.getByLabel('Server address')).toBeVisible();
	await expect(form.getByLabel('Skip TLS certificate verification')).toBeVisible();
	await expect(form.getByLabel('API key')).toBeVisible();

	await service.selectOption('cloud');
	await expect(form.getByLabel('Server address')).toHaveCount(0);
	await expect(form.getByLabel('Skip TLS certificate verification')).toHaveCount(0);
	await expect(form.getByLabel('Account key')).toBeVisible();
	await expect(form.getByRole('button', { name: 'Test' })).toHaveCount(0);

	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form.getByText('required', { exact: true })).toBeVisible();
	await form.getByLabel('Name', { exact: true }).fill('Cloud');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toHaveCount(0);
	await expect(list.getByTestId('connection')).toHaveCount(2);
	await expect(list.getByTestId('connection').nth(1)).toContainText(
		'Cloud account · https://api.cloud.example'
	);
	await expect(list.getByTestId('connection').nth(1)).toContainText('Key not set');
});

test('a new key is typed once and saved after the dashboard', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await expect(form.getByTestId('secret-field')).toContainText('Saved');
	await expect(form.getByLabel('API key')).toHaveCount(0);
	await form.getByRole('button', { name: 'Replace' }).click();
	const input = form.getByLabel('API key');
	await expect(input).toHaveAttribute('type', 'password');
	// Password managers must not save or fill it.
	await expect(input).toHaveAttribute('autocomplete', 'new-password');
	await expect(input).toHaveAttribute('data-1p-ignore', '');
	await expect(input).toHaveAttribute('data-lpignore', 'true');
	await expect(input).toHaveValue('');
	await input.fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();

	const list = page.getByRole('dialog', { name: 'Connections' });
	await expect(list.getByTestId('connection')).toContainText(
		'Key saved when you save the dashboard'
	);
	await expect(list).not.toContainText(KEY);
	await list.getByRole('button', { name: 'Close' }).click();
	await save(page);

	expect(m.log).toEqual(['PUT /api/config', 'PUT /api/connections/k1/secret']);
	expect(JSON.stringify(m.bodies['PUT /api/config'])).not.toContain(KEY);
	expect(m.bodies['PUT /api/connections/k1/secret']).toEqual({ value: KEY });
});

test('a key can be removed, and a new connection gets its key', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	let form = await editK1(page);
	await form.getByRole('button', { name: 'Remove' }).click();
	await expect(form.getByTestId('secret-field')).toContainText('Removed when you save');
	await form.getByRole('button', { name: 'Apply' }).click();

	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: '+ Add connection' }).click();
	form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Name', { exact: true }).fill('Office');
	await form.getByLabel('Server address').fill('https://office.lan');
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Close' }).click();
	await save(page);

	const sent = m.bodies['PUT /api/config'] as { connections: { id: string; name: string }[] };
	const office = sent.connections.find((c) => c.name === 'Office')!;
	expect(sent.connections[1]).toEqual({
		id: office.id,
		integration: 'media',
		name: 'Office',
		options: { url: 'https://office.lan' }
	});
	expect(JSON.stringify(sent)).not.toContain(KEY);
	expect(m.log).toEqual([
		'PUT /api/config',
		'DELETE /api/connections/k1/secret',
		`PUT /api/connections/${office.id}/secret`
	]);
	expect(m.bodies[`PUT /api/connections/${office.id}/secret`]).toEqual({ value: KEY });
});

test('a key that fails to save stays pending and is reported', async ({ page }) => {
	const m = await mock(page, { secret: savedKey, secretStatus: 500 });
	const form = await editK1(page);
	await form.getByRole('button', { name: 'Replace' }).click();
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await page
		.getByRole('dialog', { name: 'Connections' })
		.getByRole('button', { name: 'Close' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();

	const alert = page.getByRole('alert');
	await expect(alert).toContainText(
		'The dashboard was saved, but not the key of “Home media”: Saving failed (HTTP 500).'
	);
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
	await alert.getByRole('button', { name: 'Connections' }).click();
	await expect(page.getByRole('dialog', { name: 'Edit connection' })).toBeVisible();
	expect(m.log).toEqual(['PUT /api/config', 'PUT /api/connections/k1/secret']);
});

test('a saved key is removed when the address changes and no key is typed', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await form.getByLabel('Server address').fill('https://other.lan');
	await expect(form.getByText(/saved key was for another address/)).toBeVisible();
	await form.getByRole('button', { name: 'Apply' }).click();
	await page
		.getByRole('dialog', { name: 'Connections' })
		.getByRole('button', { name: 'Close' })
		.click();
	await save(page);
	expect(m.log).toEqual(['PUT /api/config', 'DELETE /api/connections/k1/secret']);
});

test('a key waiting for Save does not follow a new address', async ({ page }) => {
	const m = await mock(page, { secret: {} });
	const list = await openConnections(page);
	await list.getByRole('button', { name: '+ Add connection' }).click();
	let form = page.getByRole('dialog', { name: 'New connection' });
	await form.getByLabel('Name', { exact: true }).fill('Office');
	await form.getByLabel('Server address').fill('https://office.lan');
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	await list.getByRole('button', { name: 'Edit Office' }).click();

	form = page.getByRole('dialog', { name: 'Edit connection' });
	await expect(form.getByTestId('secret-field')).toContainText(
		'Key saved when you save the dashboard'
	);
	await form.getByLabel('Server address').fill('https://elsewhere.lan');
	await expect(form.getByText(/saved key was for another address/)).toBeVisible();
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('There is no key to test with: type it first');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection').nth(1)).toContainText('Key not set');
	await list.getByRole('button', { name: 'Close' }).click();
	await save(page);
	expect(m.log).toEqual(['PUT /api/config']);
	expect(m.log.some((l) => l.includes('/test'))).toBe(false);
});

test('going back to the saved address keeps the saved key', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	let form = await editK1(page);
	await form.getByLabel('Server address').fill('https://other.lan');
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Apply' }).click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	await list.getByRole('button', { name: 'Edit Home media' }).click();
	form = page.getByRole('dialog', { name: 'Edit connection' });
	await form.getByLabel('Server address').fill('https://media.lan');
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(list.getByTestId('connection')).toContainText('Key saved');
	await list.getByRole('button', { name: 'Close' }).click();
	// Nothing changed in the end: no key is sent or removed.
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	expect(m.log).toEqual([]);
});

test('a key over the size limit keeps the form open', async ({ page }) => {
	await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await form.getByRole('button', { name: 'Replace' }).click();
	await form.getByLabel('API key').fill('k'.repeat(4097));
	await form.getByRole('button', { name: 'Apply' }).click();
	await expect(form).toBeVisible();
	await expect(form.getByText('too long', { exact: false })).toBeVisible();
});

test('Test after Remove asks for a key instead of using the saved one', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await form.getByRole('button', { name: 'Remove' }).click();
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('There is no key to test with: type it first');
	expect(m.log).toEqual([]);
});

test('Test sends the draft and the typed key, and explains the answer', async ({ page }) => {
	const m = await mock(page, {
		secret: savedKey,
		holdTest: true,
		test: { ok: false, error: { code: 'upstream_unauthorized', status: 401 } }
	});
	const form = await editK1(page);
	await form.getByRole('button', { name: 'Replace' }).click();
	await form.getByLabel('API key').fill(KEY);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Testing…');
	m.release();
	await expect(form.getByRole('status')).toHaveText(
		'The service rejected the key (wrong or expired)'
	);
	expect(m.bodies['POST /api/connections/k1/test']).toEqual({
		connection: { integration: 'media', name: 'Home media', options: { url: 'https://media.lan' } },
		secret: KEY
	});
});

test('Test without a typed key uses the saved one', async ({ page }) => {
	const m = await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByRole('status')).toHaveText('Connection works');
	expect(m.bodies['POST /api/connections/k1/test']).not.toHaveProperty('secret');
});

test('warns about plain http and about skipping TLS checks', async ({ page }) => {
	await mock(page, { secret: savedKey });
	const form = await editK1(page);
	await expect(form.getByText('The key will be sent unencrypted')).toHaveCount(0);
	await form.getByLabel('Server address').fill('http://media.lan');
	// Another address: the saved key no longer applies.
	await expect(form.getByText(/saved key was for another address/)).toBeVisible();
	await expect(form.getByText(/The key will be sent unencrypted/)).toHaveCount(0);
	await form.getByLabel('API key').fill(KEY);
	await expect(form.getByText(/The key will be sent unencrypted/)).toBeVisible();

	await form.getByLabel('Skip TLS certificate verification').check();
	await expect(form.getByText(/will trust any certificate/)).toBeVisible();
});

test('a key saved for another address asks for it again', async ({ page }) => {
	await mock(page, { secret: { k1: { set: true, matches: false, updatedAt: '' } } });
	const list = await openConnections(page);
	await expect(list.getByTestId('connection')).toContainText(
		'Key saved for another address — enter it again'
	);
});

test.describe('in card forms', () => {
	test('the connection field lists the integration connections', async ({ page }) => {
		await mock(page, { secret: savedKey });
		await startEditing(page);
		await page.getByTestId('integration-face').click();
		const card = page.getByRole('dialog', { name: 'Edit card: Latest media' });
		const server = card.getByLabel('Server');
		await expect(server).toHaveValue('k1');
		await expect(server.getByRole('option')).toHaveText(['Home media']);

		await card.getByRole('button', { name: 'Manage connections' }).click();
		const list = page.getByRole('dialog', { name: 'Connections' });
		await list.getByRole('button', { name: 'Edit Home media' }).click();
		const form = page.getByRole('dialog', { name: 'Edit connection' });
		await expect(
			form.getByText('Cards using it: 1. Change them before deleting it.')
		).toBeVisible();
		await expect(form.getByRole('button', { name: 'Delete connection' })).toHaveCount(0);
		await form.getByRole('button', { name: 'Cancel' }).click();
		await list.getByRole('button', { name: 'Close' }).click();
		await expect(card).toBeVisible();
	});

	test('a new card picks the only connection', async ({ page }) => {
		await mock(page, { secret: savedKey });
		await startEditing(page);
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		await page
			.getByRole('dialog', { name: 'What kind of card?' })
			.getByRole('button', { name: 'Latest media' })
			.click();
		const card = page.getByRole('dialog', { name: 'New card: Latest media' });
		await expect(card.getByLabel('Server')).toHaveValue('k1');
	});

	test('a save refused for an unknown connection says so', async ({ page }) => {
		await mock(page, {
			configStatus: 422,
			configError: {
				error: 'invalid_config',
				details: [
					{ path: 'boards[0].sections[0].cards[0].options.server', code: 'unknown_connection' }
				]
			}
		});
		await startEditing(page);
		await page
			.getByRole('toolbar', { name: 'Edit mode' })
			.getByRole('button', { name: 'Board settings', exact: true })
			.click();
		const board = page.getByRole('dialog', { name: 'Edit board' });
		await board.getByLabel('Title').fill('Home 2');
		await board.getByRole('button', { name: 'Apply' }).click();
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByTestId('save-problems')).toContainText(
			'choose a connection of this integration'
		);
	});
});

test('a card without its key points to Connections', async ({ page }) => {
	await mock(page, {
		secret: { k1: { set: false } },
		values: {
			cMedia: {
				value: null,
				fetchedAt: null,
				stale: false,
				error: { code: 'missing_secret', at: '2026-12-07T10:00:00Z' }
			}
		}
	});
	await page.goto('/');
	const card = page.getByTestId('integration');
	await expect(card.getByTestId('integration-error')).toHaveText(
		'Key missing — set it in Connections'
	);
	await card.getByRole('button', { name: 'Connections' }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toBeVisible();
	const form = page.getByRole('dialog', { name: 'Edit connection' });
	await expect(form.getByLabel('API key')).toBeVisible();
	await expect(page.getByRole('dialog', { name: 'Connections' })).toBeAttached();
});
