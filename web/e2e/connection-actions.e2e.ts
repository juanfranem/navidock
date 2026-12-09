import type { Page } from '@playwright/test';
import { expect, SCHEMA_VERSION, test } from './helpers';

// The "Allow actions" switch of the Connections dialog (M17a, ADR 0073). No
// built-in offers the switch yet, so the catalog, config and session are mocked.

test.use({ locale: 'en-US', viewport: { width: 1280, height: 900 } });

const manifest = (id: string, actionSwitch: boolean) => ({
	id,
	version: '1.0.0',
	contract: 1,
	connection: {
		labelKey: 'conn',
		fields: [{ key: 'url', type: 'url', labelKey: 'f.url', required: true }],
		urlField: 'url',
		insecureTls: false,
		actionSwitch,
		testable: false
	},
	cards: [],
	i18n: { en: { conn: id === 'ops' ? 'Ops server' : 'Plain server', 'f.url': 'Address' } }
});

async function mock(page: Page, opts: { login: boolean; allowActions?: boolean }) {
	const doc = {
		version: SCHEMA_VERSION,
		connections: [
			{
				id: 'k1',
				integration: 'ops',
				name: 'Home ops',
				...(opts.allowActions ? { allowActions: true } : {}),
				options: { url: 'https://ops.lan' }
			}
		],
		boards: [
			{
				id: 'bHome',
				slug: 'home',
				title: 'Home',
				sections: [{ id: 'sMain', title: 'Main', span: 2, cards: [] }]
			}
		]
	};
	const puts: { connections: { id: string; allowActions?: boolean }[] }[] = [];
	await page.route('**/api/integrations', (route) =>
		route.fulfill({
			json: { contract: 1, integrations: [manifest('ops', true), manifest('plain', false)] }
		})
	);
	await page.route('**/api/values*', (route) => route.fulfill({ json: {} }));
	await page.route('**/api/session', (route) =>
		route.fulfill({
			json: opts.login
				? {
						enabled: true,
						guestView: false,
						user: { name: 'admin', source: 'session', linked: false },
						sso: null
					}
				: { enabled: false, guestView: false, user: null, sso: null }
		})
	);
	await page.route('**/api/connections/*/secret', (route) =>
		route.fulfill({ status: 404, json: { error: 'unknown_connection' } })
	);
	await page.route('**/api/config', async (route) => {
		const req = route.request();
		if (req.method() === 'PUT') {
			const body = JSON.parse(req.postData() ?? '{}') as (typeof puts)[number];
			puts.push(body);
			Object.assign(doc, body);
		}
		await route.fulfill({ json: doc, headers: { ETag: `"${puts.length + 1}"` } });
	});
	return puts;
}

async function openForm(page: Page, edit: boolean) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page
		.getByRole('toolbar', { name: 'Edit mode' })
		.getByRole('button', { name: 'Connections' })
		.click();
	const list = page.getByRole('dialog', { name: 'Connections' });
	if (edit) {
		await list.getByRole('button', { name: 'Edit Home ops' }).click();
		return page.getByRole('dialog', { name: 'Edit connection' });
	}
	await list.getByRole('button', { name: '+ Add connection' }).click();
	return page.getByRole('dialog', { name: 'New connection' });
}

test('the switch is offered only by integrations that have it, and starts off', async ({
	page
}) => {
	await mock(page, { login: true });
	const form = await openForm(page, false);
	const box = form.getByLabel('Allow actions');
	await expect(box).toBeVisible();
	await expect(box).not.toBeChecked();
	await expect(form.getByText('Lets signed-in users run actions')).toBeVisible();

	await form.getByLabel('Service').selectOption('plain');
	await expect(form.getByLabel('Allow actions')).toHaveCount(0);
});

test('checking it saves allowActions: true; unchecking drops the key', async ({ page }) => {
	const puts = await mock(page, { login: true });
	const form = await openForm(page, true);
	await form.getByLabel('Allow actions').check();
	await form.getByRole('button', { name: 'Apply' }).click();
	await page
		.getByRole('dialog', { name: 'Connections' })
		.getByRole('button', { name: 'Close' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(puts).toHaveLength(1);
	expect(puts[0].connections[0].allowActions).toBe(true);

	const again = await openForm(page, true);
	await expect(again.getByLabel('Allow actions')).toBeChecked();
	await again.getByLabel('Allow actions').uncheck();
	await again.getByRole('button', { name: 'Apply' }).click();
	await page
		.getByRole('dialog', { name: 'Connections' })
		.getByRole('button', { name: 'Close' })
		.click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(puts).toHaveLength(2);
	expect(Object.hasOwn(puts[1].connections[0], 'allowActions')).toBe(false);
});

test('changing the integration unchecks it', async ({ page }) => {
	await mock(page, { login: true });
	const form = await openForm(page, false);
	await form.getByLabel('Allow actions').check();
	await form.getByLabel('Service').selectOption('plain');
	await form.getByLabel('Service').selectOption('ops');
	await expect(form.getByLabel('Allow actions')).not.toBeChecked();
});

test('with login off, a hint says actions also need login', async ({ page }) => {
	await mock(page, { login: false });
	const form = await openForm(page, false);
	const hint = form.getByText('Actions also need login turned on');
	await expect(hint).toHaveCount(0);
	await form.getByLabel('Allow actions').check();
	await expect(hint).toBeVisible();
	await form.getByLabel('Allow actions').uncheck();
	await expect(hint).toHaveCount(0);
});
