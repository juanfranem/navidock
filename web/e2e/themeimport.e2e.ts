import { createServer, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import type { Page } from '@playwright/test';
import { expect, fixture, seed, test } from './helpers';

test.use({ locale: 'en-US' });

const RED = 'rgb(255, 0, 0)';
const DARK_BG = 'rgb(18, 20, 24)'; // #121418
const LIGHT_BG = 'rgb(246, 247, 249)'; // #f6f7f9

// A local stand-in for a site that publishes theme files; never the internet.
let server: Server;
let base = '';
test.beforeAll(async () => {
	server = createServer((req, res) => {
		const files: Record<string, string> = {
			'/red.json': '{"navidockTheme":1,"mode":"dark","dark":{"bg":"#ff0000"}}',
			'/config.json': fixture('config.json')
		};
		const body = files[req.url ?? ''];
		res.writeHead(body ? 200 : 404, { 'Content-Type': 'application/json' });
		res.end(body ?? '{}');
	});
	await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
	base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});
test.afterAll(() => new Promise<void>((done) => server.close(() => done())));

const bodyBg = (page: Page) =>
	page.locator('body').evaluate((el) => getComputedStyle(el).backgroundColor);

async function openAppearance(page: Page, name = 'Theme web address') {
	await page.goto('/settings/appearance');
	const dlg = page.getByRole('main');
	return { dlg, url: dlg.getByRole('textbox', { name }) };
}

test('a theme imported from a web address previews and saves', async ({ page, request }) => {
	await seed(request, fixture('config.json'));
	await page.emulateMedia({ colorScheme: 'light' });
	const { dlg, url } = await openAppearance(page);

	// Errors are translated and leave the current theme alone.
	await url.fill('not a web address');
	await dlg.getByRole('button', { name: 'Import' }).click();
	await expect(dlg.getByText('Enter a full web address')).toBeVisible();
	await expect(url).toHaveAttribute('aria-invalid', 'true');
	// The message sits below the field, not over it.
	const msg = dlg.getByText('Enter a full web address');
	const [fieldBox, msgBox] = [await url.boundingBox(), await msg.boundingBox()];
	expect(msgBox!.y).toBeGreaterThanOrEqual(fieldBox!.y + fieldBox!.height);

	await url.fill(`${base}/config.json`);
	await url.press('Enter'); // imports; does not submit anything
	await expect(dlg.getByText('does not contain a valid NaviDock theme')).toBeVisible();

	await url.fill(`${base}/missing.json`);
	await url.press('Enter');
	await expect(dlg.getByText('Could not download the theme')).toBeVisible();
	await expect.poll(() => bodyBg(page)).toBe(LIGHT_BG);

	// The imported theme previews on the page.
	await url.fill(`${base}/red.json`);
	await dlg.getByRole('button', { name: 'Import' }).click();
	await expect(dlg.getByText('Theme imported.')).toBeVisible();
	await expect(dlg.getByRole('radio', { name: 'Dark' })).toBeChecked();
	await expect.poll(() => bodyBg(page)).toBe(RED);

	// Save stores it.
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	const doc = (await (await request.get('/api/config')).json()) as { settings?: unknown };
	expect(doc.settings).toEqual({ theme: { mode: 'dark', dark: { bg: '#ff0000' } } });
});

test('cancelling an imported theme puts the old one back', async ({ page, request }) => {
	await seed(request, fixture('config.json'));
	await page.emulateMedia({ colorScheme: 'dark' });
	const { url } = await openAppearance(page);
	await url.fill(`${base}/red.json`);
	await url.press('Enter');
	await expect.poll(() => bodyBg(page)).toBe(RED);
	page.once('dialog', (d) => void d.accept()); // "discard changes?"
	await page.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect.poll(() => bodyBg(page)).toBe(DARK_BG);
});

test.describe('es', () => {
	test.use({ locale: 'es-ES' });

	test('import errors are translated', async ({ page, request }) => {
		await seed(request, fixture('config.json'));
		const { dlg, url } = await openAppearance(page, 'Dirección web del tema');
		await url.fill(`${base}/config.json`);
		await dlg.getByRole('button', { name: 'Importar' }).click();
		await expect(dlg.getByText('no contiene un tema de NaviDock válido')).toBeVisible();
	});
});
