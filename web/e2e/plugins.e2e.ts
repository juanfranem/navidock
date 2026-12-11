import type { Page, Request } from '@playwright/test';
import { expect, openSettings, SCHEMA_VERSION, test } from './helpers';

// M8e: the Plugins section of the settings page (M22f). Every plugin, catalog, values and config call is
// answered here (page.route): no GitHub, no backend plugins.

test.use({ locale: 'en-US', viewport: { width: 1280, height: 900 } });

const SHA = 'a1b2c3d4e5f6'.padEnd(64, '0');
const SHA2 = 'f0e1d2c3b4a5'.padEnd(64, '9');

const rssManifest = {
	id: 'rss',
	version: '1.0.0',
	contract: 1,
	cards: [
		{
			type: 'rss.feed',
			labelKey: 'card',
			view: 'list',
			stat: false,
			ttlSec: 600,
			w: 1,
			h: 1,
			fields: [{ key: 'url', type: 'url', labelKey: 'f.url', required: true }]
		}
	],
	i18n: { en: { card: 'RSS feed', 'f.url': 'Feed address' } }
};

const doc = {
	version: SCHEMA_VERSION,
	boards: [
		{
			id: 'bHome',
			slug: 'home',
			title: 'Home',
			sections: [
				{
					id: 's1',
					title: 'Main',
					span: 2,
					cards: [{ id: 'cFeed', type: 'rss.feed', w: 1, h: 1, options: { url: 'https://a.lan' } }]
				}
			]
		}
	]
};

const installed = (version = '1.0.0', previousVersion?: string) => ({
	plugins: [
		{
			id: 'rss',
			source: 'github.com/acme/navidock-rss',
			version,
			...(previousVersion ? { previousVersion } : {}),
			installedAt: '2026-12-01T00:00:00Z',
			nameKey: 'plugin.name',
			hosts: ['feeds.example.org']
		}
	],
	i18n: { rss: { en: { 'plugin.name': 'RSS reader' }, es: { 'plugin.name': 'Lector RSS' } } }
});

function preview(
	version = '1.0.0',
	sha256 = SHA,
	hosts = ['feeds.example.org', '*.lan', '192.168.1.10']
) {
	return {
		source: 'github.com/acme/navidock-rss',
		versions: [
			{ version: '9.0.0', error: 'host_too_old' },
			{ version, publishedAt: '2026-11-20T10:00:00Z' }
		],
		plugin: {
			id: 'rss',
			version,
			publishedAt: '2026-11-20T10:00:00Z',
			sha256,
			nameKey: 'plugin.name',
			descriptionKey: 'plugin.description',
			hosts,
			hostRisks: { '*.lan': 'wide_wildcard', '192.168.1.10': 'private' },
			cards: [
				{
					type: 'rss.feed',
					labelKey: 'card',
					urlField: { key: 'url', labelKey: 'f.url' },
					fields: [{ key: 'token', labelKey: 'f.token' }]
				},
				{
					type: 'rss.top',
					labelKey: 'card2',
					host: 'feeds.example.org',
					scheme: 'http',
					fields: [
						{ key: 'token', labelKey: 'f.token' },
						{ key: 'city', labelKey: 'f.city' }
					]
				},
				{ type: 'rss.odd', labelKey: 'card3', fields: [] }
			],
			i18n: {
				en: {
					'plugin.name': '<img src=x onerror=alert(1)>RSS reader',
					'plugin.description': 'Reads <b>feeds</b>.',
					card: 'RSS feed',
					card2: 'Top stories',
					'f.url': 'Feed address',
					'f.token': 'Access token',
					'f.city': 'City',
					card3: 'Odd card'
				}
			}
		}
	};
}

const notInstalled = {
	value: null,
	fetchedAt: null,
	stale: false,
	error: { code: 'not_installed', at: '2026-12-01T00:00:00Z' }
};
const live = {
	value: { data: { items: [{ title: 'Live story' }] } },
	fetchedAt: '2026-12-01T00:00:00Z',
	stale: false,
	error: null
};

interface State {
	user: boolean;
	installed: boolean;
	/** The plugin list answered while installed. */
	list: unknown;
	calls: { method: string; path: string; body: unknown }[];
	/** Answers plugin calls by "METHOD path"; default answers below. */
	answers: Record<string, { status: number; json?: unknown; gate?: Promise<void> }>;
}

async function mock(page: Page, init: Partial<State> = {}): Promise<State> {
	const s: State = {
		user: true,
		installed: false,
		list: installed(),
		calls: [],
		answers: {},
		...init
	};
	await page.route('**/api/auth/session', (route) =>
		route.fulfill({
			json: {
				enabled: false,
				guestView: false,
				user: s.user ? { name: 'ana', source: 'proxy' } : null
			}
		})
	);
	await page.route('**/api/config', (route) =>
		route.fulfill({ json: doc, headers: { ETag: '"1"' } })
	);
	await page.route('**/api/integrations', (route) =>
		route.fulfill({ json: { contract: 1, integrations: s.installed ? [rssManifest] : [] } })
	);
	await page.route('**/api/values*', (route) =>
		route.fulfill({ json: { cFeed: s.installed ? live : notInstalled } })
	);
	await page.route(/\/api\/plugins(\/.*)?$/, async (route) => {
		const req: Request = route.request();
		const path = new URL(req.url()).pathname;
		const body: unknown = req.postData() ? JSON.parse(req.postData()!) : undefined;
		s.calls.push({ method: req.method(), path, body });
		const key = `${req.method()} ${path}`;
		const a = s.answers[key];
		if (a) {
			await a.gate;
			if (a.status < 300 && key !== 'POST /api/plugins/preview' && !key.endsWith('/check')) {
				s.installed = req.method() !== 'DELETE';
			}
			return a.status === 204
				? route.fulfill({ status: 204, body: '' })
				: route.fulfill({ status: a.status, json: a.json });
		}
		if (key === 'GET /api/plugins')
			return route.fulfill({ json: s.installed ? s.list : { plugins: [], i18n: {} } });
		return route.fulfill({ status: 500, json: { error: 'internal' } });
	});
	return s;
}

async function openPlugins(page: Page) {
	await openSettings(page, 'plugins');
	return page.locator('section.content');
}

test.describe('plugins section', () => {
	test('the entry is shown only to a signed-in user; login_required asks to sign in', async ({
		page
	}) => {
		const s = await mock(page, { user: false });
		await openSettings(page, 'users');
		const menu = page.getByRole('navigation', { name: 'Settings sections' });
		await expect(menu.getByRole('link', { name: 'Plugins', exact: true })).toHaveCount(0);

		s.user = true;
		s.answers['GET /api/plugins'] = { status: 403, json: { error: 'login_required' } };
		await page.reload();
		const dlg = await openPlugins(page);
		await expect(dlg.getByRole('alert')).toHaveText('Sign in to manage plugins.');
		await expect(dlg.getByRole('button', { name: /Add plugin/ })).toHaveCount(0);
	});

	test('lists installed plugins, broken ones too, as text, with a safe source link', async ({
		browser
	}) => {
		const list = {
			plugins: [
				{ ...installed().plugins[0], previousVersion: '0.9.0' },
				{
					id: 'broken',
					source: 'github.com/acme/broken',
					version: '2.0.0',
					installedAt: '2026-12-01T00:00:00Z',
					error: 'checksum_mismatch'
				}
			],
			i18n: { rss: installed().i18n.rss }
		};
		for (const [locale, texts] of [
			['en-US', ['RSS reader', 'Not working: the stored file was changed']],
			['es-ES', ['Lector RSS', 'No funciona: el archivo guardado ha cambiado']]
		] as const) {
			const context = await browser.newContext({ locale });
			const page = await context.newPage();
			await mock(page, { installed: true, list });
			await page.goto('/settings/plugins');
			const dlg = page.locator('section.content');
			const items = dlg.getByTestId('plugin');
			await expect(items).toHaveCount(2);
			await expect(items.first()).toContainText(texts[0]);
			await expect(items.first()).toContainText('rss');
			await expect(items.first()).toContainText('1.0.0');
			const link = items.first().getByRole('link', { name: 'acme/navidock-rss' });
			await expect(link).toHaveAttribute('href', 'https://github.com/acme/navidock-rss');
			await expect(link).toHaveAttribute('rel', 'noopener noreferrer');
			// No translated name: the id.
			await expect(items.nth(1).locator('strong')).toHaveText('broken');
			await expect(items.nth(1).getByTestId('plugin-broken')).toHaveText(texts[1]);
			await context.close();
		}
	});

	test('loads only when opened; empty state', async ({ page }) => {
		await mock(page);
		await openSettings(page, 'general');
		const menu = page.getByRole('navigation', { name: 'Settings sections' });
		await expect(menu.getByRole('link', { name: 'Plugins', exact: true })).toBeVisible();
		// The panel's code comes with a dynamic import when it is opened (AC8).
		const chunks: string[] = [];
		page.on('request', (r) => {
			if (r.url().includes('/_app/immutable/')) chunks.push(r.url());
		});
		await menu.getByRole('link', { name: 'Plugins', exact: true }).click();
		const dlg = page.locator('section.content');
		await expect(dlg.getByTestId('plugins-empty')).toContainText('No plugins installed');
		expect(chunks.length).toBeGreaterThan(0);
		await expect(dlg.getByRole('button', { name: /Add plugin/ })).toHaveAccessibleName(
			'+ Add plugin'
		);
		// Nothing here goes through Save (AC3).
		await expect(dlg.getByTestId('saved-at-once')).toBeVisible();
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	});

	test('add → preview → install: exact digest, catalog reload, card goes live', async ({
		page
	}) => {
		const s = await mock(page);
		s.answers['POST /api/plugins/preview'] = { status: 200, json: preview() };
		s.answers['POST /api/plugins'] = { status: 201, json: installed() };
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: /Add plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		const repo = add.getByLabel('GitHub repository');

		// Checked here first, with the same rules as the server.
		await repo.fill('https://gitlab.com/acme/rss');
		await add.getByRole('button', { name: 'Review' }).click();
		await expect(repo).toHaveAttribute('aria-invalid', 'true');
		await expect(add.locator('#plugin-repo-error')).toHaveText(
			'Enter a GitHub repository: https://github.com/owner/repo or owner/repo'
		);
		expect(s.calls).toEqual([{ method: 'GET', path: '/api/plugins', body: undefined }]);

		await repo.fill('https://github.com/acme/navidock-rss');
		await add.getByRole('button', { name: 'Review' }).click();
		const pv = add.getByTestId('plugin-preview');
		await expect(pv).toBeVisible();
		expect(s.calls.at(-1)).toEqual({
			method: 'POST',
			path: '/api/plugins/preview',
			body: { source: 'github.com/acme/navidock-rss' }
		});
		// Manifest strings are text, never markup (Q2 = A).
		await expect(pv.getByTestId('plugin-name')).toHaveText(
			'<img src=x onerror=alert(1)>RSS reader'
		);
		await expect(pv.locator('img, b')).toHaveCount(0);
		await expect(pv.getByTestId('plugin-description')).toHaveText('Reads <b>feeds</b>.');
		await expect(pv.getByRole('link', { name: 'acme/navidock-rss' })).toHaveAttribute(
			'rel',
			'noopener noreferrer'
		);
		await expect(pv.getByTestId('plugin-version')).toHaveText('1.0.0, released Nov 20, 2026');
		await expect(pv.getByTestId('plugin-cards').locator('li')).toHaveText([
			'RSS feed (rss.feed)',
			'Top stories (rss.top)',
			'Odd card (rss.odd)'
		]);
		const hosts = pv.getByTestId('plugin-hosts').locator('li');
		await expect(hosts).toHaveText([
			'feeds.example.org',
			'*.lan ⚠ every host of a whole domain',
			'192.168.1.10 ⚠ local network'
		]);
		await expect(pv.getByTestId('plugin-third-party')).toContainText('made by third parties');
		await expect(pv.getByTestId('plugin-plain-text')).toHaveText(
			'The text fields of this plugin’s cards are stored in plain text in config.json and in its export: do not type API keys or passwords into them.'
		);
		await expect(pv.getByTestId('plugin-sends').locator('li')).toHaveText([
			'RSS feed: Requests go to the address in “Feed address”. Fields sent: “Access token”.',
			'Top stories: Requests go to http://feeds.example.org. Fields sent: “Access token” and “City”. They travel unencrypted, over plain http.',
			'Odd card: Where this card sends its fields is unknown.'
		]);
		await expect(pv.getByTestId('plugin-hosts-legend')).toContainText(
			'Unmarked hosts are not checked'
		);
		await expect(pv.getByTestId('plugin-refused')).toHaveText('9.0.0: needs a newer NaviDock');
		const digest = pv.getByTestId('plugin-digest');
		await expect(digest).toHaveValue('a1b2c3d4e5f6…');
		await digest.focus();
		await expect(digest).toHaveValue(SHA);

		await add.getByRole('button', { name: 'Install' }).click();
		await expect(add).toBeHidden();
		expect(s.calls.at(-1)).toEqual({
			method: 'POST',
			path: '/api/plugins',
			body: { source: 'github.com/acme/navidock-rss', version: '1.0.0', sha256: SHA }
		});
		await expect(dlg.getByTestId('plugins-notice')).toHaveText(
			'Installed <img src=x onerror=alert(1)>RSS reader 1.0.0. Its card types are in “Add card”.'
		);
		await expect(dlg.getByTestId('plugin')).toHaveCount(1);
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await page.getByRole('navigation', { name: 'Boards' }).getByRole('link').first().click();
		await page.getByRole('button', { name: 'Edit', exact: true }).click();

		// The catalog reloaded: the new type is in the picker, no page reload.
		await page.getByRole('button', { name: /Add card/ }).click();
		const picker = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(picker.getByRole('button', { name: 'RSS feed' })).toBeVisible();
		await picker.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('button', { name: 'Cancel', exact: true }).click();
		await expect(page.locator('[data-view="list"]')).toContainText('Live story');
		await expect(page.getByTestId('integration-error')).toHaveCount(0);
	});

	test('a changed release, package problems and API errors are explained', async ({ page }) => {
		const s = await mock(page);
		s.answers['POST /api/plugins/preview'] = { status: 200, json: preview() };
		s.answers['POST /api/plugins'] = { status: 409, json: { error: 'digest_changed' } };
		await openPlugins(page);
		await page.getByRole('button', { name: /Add plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		await add.getByLabel('GitHub repository').fill('acme/navidock-rss');
		await add.getByRole('button', { name: 'Review' }).click();
		await add.getByRole('button', { name: 'Install' }).click();
		await expect(add.getByRole('alert')).toHaveText(
			'The release changed since the preview; review again.'
		);
		await expect(add.getByTestId('plugin-preview')).toHaveCount(0);
		await expect(add.getByRole('button', { name: 'Review' })).toBeVisible();

		s.answers['POST /api/plugins/preview'] = {
			status: 422,
			json: {
				error: 'invalid_plugin',
				problems: [
					{ path: 'manifest.cards[0].view', code: 'unsupported_view' },
					{ path: 'manifest.cards[0].fetch.headers.Cookie', code: 'denied_header' },
					{ path: 'x', code: 'brand_new_code' }
				]
			}
		};
		await add.getByRole('button', { name: 'Review' }).click();
		await expect(add.getByRole('alert')).toContainText('This plugin package is not valid.');
		await expect(add.getByTestId('plugin-problems').locator('li')).toHaveText([
			'manifest.cards[0].view: card view not supported',
			'manifest.cards[0].fetch.headers.Cookie: header not allowed',
			'x: brand_new_code'
		]);

		for (const [status, error, text] of [
			[404, 'source_not_found', 'That GitHub repository does not exist or is private.'],
			[409, 'already_installed', 'This plugin is already installed.'],
			[409, 'id_taken', 'Another plugin or a built-in integration already uses this plugin’s id.'],
			[409, 'busy', 'Another plugin change is in progress. Try again in a moment.'],
			[502, 'github_unavailable', 'GitHub is not answering. Try again later.']
		] as const) {
			s.answers['POST /api/plugins/preview'] = { status, json: { error } };
			await add.getByRole('button', { name: 'Review' }).click();
			await expect(add.getByRole('alert')).toHaveText(text);
		}
	});

	test('errors in Spanish', async ({ browser }) => {
		const context = await browser.newContext({ locale: 'es-ES' });
		const page = await context.newPage();
		const s = await mock(page);
		s.answers['POST /api/plugins/preview'] = {
			status: 422,
			json: {
				error: 'no_compatible_version',
				versions: [{ version: '2.0.0', error: 'host_too_old' }]
			}
		};
		await page.goto('/settings/plugins');
		await page.getByRole('button', { name: /Añadir plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Añadir plugin' });
		await add.getByLabel('Repositorio de GitHub').fill('acme/rss');
		await add.getByRole('button', { name: 'Revisar' }).click();
		await expect(add.getByRole('alert')).toContainText(
			'Ninguna versión de este plugin funciona con este NaviDock.'
		);
		await expect(add.getByTestId('plugin-refused')).toHaveText(
			'2.0.0: necesita un NaviDock más reciente'
		);
		await context.close();
	});

	test('check for updates, review with new hosts marked, update; roll back', async ({ page }) => {
		const s = await mock(page, { installed: true });
		s.answers['POST /api/plugins/rss/check'] = {
			status: 200,
			json: { id: 'rss', version: '1.0.0', versions: [{ version: '1.2.0' }, { version: '1.1.0' }] }
		};
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: preview('1.2.0', SHA2, ['feeds.example.org', 'api.new.example'])
		};
		s.answers['POST /api/plugins/rss/update'] = { status: 200, json: installed('1.2.0', '1.0.0') };
		const dlg = await openPlugins(page);
		// Nothing is checked until asked (Q7 = A).
		expect(s.calls.map((c) => c.path)).toEqual(['/api/plugins']);
		await expect(dlg.getByRole('button', { name: /Roll back/ })).toHaveCount(0);

		await dlg.getByRole('button', { name: 'Check for updates of RSS reader' }).click();
		const upd = page.getByRole('dialog', { name: 'Update RSS reader' });
		await upd.getByRole('button', { name: 'Review 1.2.0' }).click();
		expect(s.calls.at(-1)).toEqual({
			method: 'POST',
			path: '/api/plugins/preview',
			body: { source: 'github.com/acme/navidock-rss', version: '1.2.0' }
		});
		const hosts = upd.getByTestId('plugin-hosts').locator('li');
		await expect(hosts).toHaveText(['feeds.example.org', 'api.new.example new in this version']);
		await expect(hosts.nth(1).locator('mark')).toBeVisible();
		await expect(upd.getByTestId('plugin-plain-text')).toBeVisible();
		await upd.getByRole('button', { name: 'Update', exact: true }).click();
		await expect(upd).toBeHidden();
		expect(s.calls.at(-1)).toEqual({
			method: 'POST',
			path: '/api/plugins/rss/update',
			body: { version: '1.2.0', sha256: SHA2 }
		});
		await expect(dlg.getByTestId('plugins-notice')).toHaveText('Updated RSS reader to 1.2.0.');

		s.answers['POST /api/plugins/rss/rollback'] = {
			status: 200,
			json: installed('1.0.0', '1.2.0')
		};
		await dlg.getByRole('button', { name: 'Roll back RSS reader to 1.0.0' }).click();
		await expect(dlg.getByTestId('plugins-notice')).toHaveText('RSS reader is back to 1.0.0.');
		expect(s.calls.at(-1)?.path).toBe('/api/plugins/rss/rollback');
		await expect(dlg.getByRole('button', { name: 'Roll back RSS reader to 1.2.0' })).toBeVisible();
	});

	test('a rollback runs once however often it is clicked; the notice says what the server did', async ({
		page
	}) => {
		const s = await mock(page, { installed: true, list: installed('1.2.0', '1.0.0') });
		let release!: () => void;
		// The server says which version is current: not necessarily the listed previous one.
		s.answers['POST /api/plugins/rss/rollback'] = {
			status: 200,
			json: installed('1.1.0', '1.2.0'),
			gate: new Promise<void>((r) => (release = r))
		};
		const dlg = await openPlugins(page);
		const button = dlg.getByRole('button', { name: 'Roll back RSS reader to 1.0.0' });
		await button.click();
		await expect(button).toHaveAttribute('aria-disabled', 'true');
		await expect(dlg.getByRole('button', { name: 'Remove RSS reader' })).toHaveAttribute(
			'aria-disabled',
			'true'
		);
		// Playwright waits for aria-disabled buttons to be enabled: force the clicks.
		await button.click({ force: true });
		await dlg
			.getByRole('button', { name: 'Check for updates of RSS reader' })
			.click({ force: true });
		await expect(page.getByRole('dialog', { name: 'Update RSS reader' })).toHaveCount(0);
		release();
		await expect(dlg.getByTestId('plugins-notice')).toHaveText('RSS reader is back to 1.1.0.');
		expect(s.calls.filter((c) => c.path.endsWith('/rollback'))).toHaveLength(1);
		await expect(dlg.getByRole('button', { name: 'Remove RSS reader' })).not.toHaveAttribute(
			'aria-disabled',
			'true'
		);
	});

	test('a late preview for a source that was changed meanwhile is dropped', async ({ page }) => {
		const s = await mock(page);
		let release!: () => void;
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: preview(),
			gate: new Promise<void>((r) => (release = r))
		};
		await openPlugins(page);
		await page.getByRole('button', { name: /Add plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		const repo = add.getByLabel('GitHub repository');
		await repo.fill('acme/navidock-rss');
		await add.getByRole('button', { name: 'Review' }).click();
		await expect(add.getByRole('status')).toHaveText('Getting the plugin from GitHub…');
		await repo.fill('acme/other');
		release();
		await expect.poll(() => s.calls.filter((c) => c.path.endsWith('/preview')).length).toBe(1);
		await expect(add.getByRole('button', { name: 'Review' })).toBeEnabled();
		await expect(add.getByTestId('plugin-preview')).toHaveCount(0);
		await expect(add.getByRole('button', { name: 'Install' })).toHaveCount(0);
	});

	test('a broken plugin marks no host as new when updating', async ({ page }) => {
		const list = installed();
		list.plugins[0] = { ...list.plugins[0], hosts: [], error: 'checksum_mismatch' } as never;
		const s = await mock(page, { installed: true, list });
		s.answers['POST /api/plugins/rss/check'] = {
			status: 200,
			json: { id: 'rss', version: '1.0.0', versions: [{ version: '1.2.0' }] }
		};
		s.answers['POST /api/plugins/preview'] = { status: 200, json: preview('1.2.0', SHA2) };
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: 'Check for updates of RSS reader' }).click();
		const upd = page.getByRole('dialog', { name: 'Update RSS reader' });
		await upd.getByRole('button', { name: 'Review 1.2.0' }).click();
		await expect(upd.getByTestId('plugin-hosts').locator('li')).toHaveCount(3);
		await expect(upd.getByTestId('plugin-hosts').locator('mark')).toHaveCount(0);
	});

	test('up to date', async ({ page }) => {
		const s = await mock(page, { installed: true });
		s.answers['POST /api/plugins/rss/check'] = {
			status: 200,
			json: { id: 'rss', version: '1.0.0', versions: [] }
		};
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: 'Check for updates of RSS reader' }).click();
		const upd = page.getByRole('dialog', { name: 'Update RSS reader' });
		await expect(upd.getByRole('status')).toHaveText('RSS reader 1.0.0 is the newest version.');
		await expect(upd.getByRole('button', { name: 'Update', exact: true })).toHaveCount(0);
	});

	test('a removal that fails shows an error toast', async ({ page }) => {
		const s = await mock(page, { installed: true });
		s.answers['DELETE /api/plugins/rss'] = { status: 500, json: { error: 'boom' } };
		await page.goto('/');
		const dlg = await openPlugins(page);
		page.once('dialog', (d) => void d.accept());
		await dlg.getByRole('button', { name: 'Remove RSS reader' }).click();
		await expect(dlg.getByTestId('plugin-error')).toBeVisible();
		await expect(page.getByTestId('toasts-error')).toContainText(
			'Something went wrong (error 500).'
		);
		await expect(page.getByTestId('toasts-ok')).toBeEmpty();
	});

	test('remove asks first; its cards then show as not installed', async ({ page }) => {
		const s = await mock(page, { installed: true });
		s.answers['DELETE /api/plugins/rss'] = { status: 204 };
		await page.goto('/');
		await expect(page.locator('[data-view="list"]')).toContainText('Live story');
		const dlg = await openPlugins(page);

		page.once('dialog', (d) => void d.dismiss());
		await dlg.getByRole('button', { name: 'Remove RSS reader' }).click();
		expect(s.calls.map((c) => c.method)).toEqual(['GET']);

		let asked = '';
		page.once('dialog', (d) => {
			asked = d.message();
			void d.accept();
		});
		await dlg.getByRole('button', { name: 'Remove RSS reader' }).click();
		await expect(dlg.getByTestId('plugins-notice')).toHaveText(
			'Removed RSS reader. Its cards show as “not installed”.'
		);
		await expect(page.getByTestId('toasts-ok')).toContainText('Removed RSS reader.');
		expect(asked).toBe(
			'Remove the plugin “RSS reader”? Its cards stay on the dashboard, shown as “not installed”, until you install it again or delete them.'
		);
		await expect(dlg.getByTestId('plugins-empty')).toBeVisible();
		await expect(dlg.getByRole('button', { name: /Add plugin/ })).toBeFocused();
		await page.getByRole('button', { name: 'Cancel', exact: true }).click();
		await expect(page.getByTestId('integration-error')).toHaveText('Plugin “rss” is not installed');
	});
});

/**
 * A preview of `version` whose connection sends its secret in `secret` ("in"
 * and "name"), with `savedSecrets` (where saved secrets were sent, #75).
 */
function connectionPreview(
	version = '1.0.0',
	sha256 = SHA,
	secret: { in: string; name: string } = { in: 'header', name: 'X-Api-Key' },
	savedSecrets: object[] = []
) {
	const base = preview(version, sha256);
	return {
		...base,
		plugin: {
			...base.plugin,
			savedSecrets,
			hosts: [],
			hostRisks: {},
			cards: [
				{
					type: 'rss.feed',
					labelKey: 'card',
					connection: true,
					fields: [],
					connectionFields: [{ key: 'site', labelKey: 'c.site' }]
				}
			],
			connection: {
				labelKey: 'conn',
				urlField: { key: 'url', labelKey: 'c.url' },
				secret: { labelKey: 'c.key', ...secret }
			},
			i18n: {
				en: {
					...base.plugin.i18n.en,
					conn: 'Feed server',
					'c.url': 'Server address',
					'c.site': 'Site',
					'c.key': 'API key'
				}
			}
		}
	};
}

test.describe('plugin connections (M8f)', () => {
	test('the preview says where the connection and its secret go, then installs', async ({
		page
	}) => {
		const s = await mock(page);
		s.answers['POST /api/plugins/preview'] = { status: 200, json: connectionPreview() };
		s.answers['POST /api/plugins'] = { status: 201, json: installed() };
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: /Add plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		await add.getByLabel('GitHub repository').fill('acme/navidock-rss');
		await add.getByRole('button', { name: 'Review' }).click();
		const pv = add.getByTestId('plugin-preview');
		await expect(pv.getByTestId('plugin-connection')).toHaveText(
			'“Feed server”: requests go to the address you type in “Server address”, and only under its path (type the service’s path too, such as /sonarr, if it has one). The secret “API key” is sent only to that address, in the X-Api-Key header; the plugin never sees it. With it, the plugin can read anything that secret allows under that address, through GET requests repeated every few minutes.'
		);
		await expect(pv.getByTestId('plugin-sends').locator('li')).toHaveText([
			'RSS feed: Requests go to the address in “Server address” of the connection. Fields sent: “Site”.'
		]);
		await add.getByRole('button', { name: 'Install' }).click();
		expect(s.calls.at(-1)).toEqual({
			method: 'POST',
			path: '/api/plugins',
			body: { source: 'github.com/acme/navidock-rss', version: '1.0.0', sha256: SHA }
		});
		// A new install moves no saved secret.
		await expect(page.getByTestId('plugin-secret-moved')).toHaveCount(0);
	});

	// #75 (D's warning): the previews compare with where the saved secrets were
	// sent when typed, not with the installed version.
	const savedHeader = { in: 'header', name: 'x-api-key' };
	const moved =
		'Your saved secret was typed to be sent in the x-api-key header; this version sends it as the apikey query parameter. Continue only if you trust this change.';

	test('(a) an update re-adding a dropped secret in the query warns; the same header does not', async ({
		page
	}) => {
		// The installed version dropped the secret: nothing to compare with there.
		const s = await mock(page, { installed: true });
		s.answers['POST /api/plugins/rss/check'] = {
			status: 200,
			json: { id: 'rss', version: '1.0.0', versions: [{ version: '1.2.0' }, { version: '1.1.0' }] }
		};
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: connectionPreview('1.2.0', SHA2, { in: 'query', name: 'apikey' }, [savedHeader])
		};
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: 'Check for updates of RSS reader' }).click();
		const upd = page.getByRole('dialog', { name: 'Update RSS reader' });
		await upd.getByRole('button', { name: 'Review 1.2.0' }).click();
		await expect(upd.getByTestId('plugin-secret-moved')).toHaveText(moved);

		// Same header, other letter case: no warning.
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: connectionPreview('1.1.0', SHA, { in: 'header', name: 'X-Api-Key' }, [savedHeader])
		};
		await upd.getByRole('button', { name: 'Review 1.1.0' }).click();
		await expect(upd.getByTestId('plugin-version')).toContainText('1.1.0');
		await expect(upd.getByTestId('plugin-secret-moved')).toHaveCount(0);
	});

	test('(b) updating a broken plugin still warns', async ({ page }) => {
		const list = installed();
		list.plugins[0] = { ...list.plugins[0], hosts: [], error: 'checksum_mismatch' } as never;
		const s = await mock(page, { installed: true, list });
		s.answers['POST /api/plugins/rss/check'] = {
			status: 200,
			json: { id: 'rss', version: '1.0.0', versions: [{ version: '1.2.0' }] }
		};
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: connectionPreview('1.2.0', SHA2, { in: 'query', name: 'apikey' }, [savedHeader])
		};
		const dlg = await openPlugins(page);
		await dlg.getByRole('button', { name: 'Check for updates of RSS reader' }).click();
		const upd = page.getByRole('dialog', { name: 'Update RSS reader' });
		await upd.getByRole('button', { name: 'Review 1.2.0' }).click();
		await expect(upd.getByTestId('plugin-secret-moved')).toHaveText(moved);
	});

	test('(c) reinstalling after a remove warns in the install preview; an unknown place too', async ({
		page
	}) => {
		const s = await mock(page);
		s.answers['POST /api/plugins/preview'] = {
			status: 200,
			json: connectionPreview('1.0.0', SHA, { in: 'query', name: 'apikey' }, [savedHeader, {}])
		};
		await openPlugins(page);
		await page.getByRole('button', { name: /Add plugin/ }).click();
		const add = page.getByRole('dialog', { name: 'Add plugin' });
		await add.getByLabel('GitHub repository').fill('acme/navidock-rss');
		await add.getByRole('button', { name: 'Review' }).click();
		await expect(add.getByTestId('plugin-secret-moved')).toHaveText([
			moved,
			'You have a saved secret for this plugin; this version sends it as the apikey query parameter. Continue only if you trust where it goes.'
		]);
	});
});
