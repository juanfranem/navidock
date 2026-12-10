import type { APIRequestContext } from '@playwright/test';
import { expect, SCHEMA_VERSION, seed, test } from './helpers';

test.use({ locale: 'en-US', viewport: { width: 1440, height: 900 } });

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

// The framed site never exists: the browser is answered from here.
async function fakeSite(page: import('@playwright/test').Page) {
	await page.route('http://embed.test/**', (route) =>
		route.fulfill({
			contentType: 'text/html',
			body: '<!doctype html><title>x</title><p id="hi">Hello from the embedded page</p>'
		})
	);
}

test('the card frames the page with the agreed sandbox and the policy allows only that origin (AC5)', async ({
	page,
	request
}) => {
	await seed(
		request,
		doc([
			{
				id: 'c1',
				type: 'embed',
				options: { title: 'Status', url: 'http://embed.test/status?x=1' }
			}
		])
	);
	await fakeSite(page);
	const page1 = page.waitForResponse(
		(r) => r.url().endsWith('/') && r.request().resourceType() === 'document'
	);
	await page.goto('/');
	const csp = (await (await page1).headerValue('content-security-policy')) ?? '';
	expect(csp).toContain('; frame-src http://embed.test;');

	const frame = page.locator('[data-testid="embed"] iframe');
	await expect(frame).toHaveAttribute('src', 'http://embed.test/status?x=1');
	await expect(frame).toHaveAttribute(
		'sandbox',
		'allow-scripts allow-same-origin allow-forms allow-popups'
	);
	await expect(frame).toHaveAttribute('referrerpolicy', 'no-referrer');
	await expect(frame).toHaveAttribute('title', 'Status');
	expect(await frame.getAttribute('allow')).toBeNull();
	await expect(page.frameLocator('[data-testid="embed"] iframe').locator('#hi')).toHaveText(
		'Hello from the embedded page'
	);
});

test('an embedded page is added and edited in edit mode, with no value request (AC6)', async ({
	page,
	request
}) => {
	await seed(request, doc([]));
	await fakeSite(page);
	const valueRequests: string[] = [];
	page.on('request', (r) => {
		if (r.url().includes('/api/values')) valueRequests.push(r.url());
	});
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: '+ Add card' }).first().click();
	await page
		.getByRole('dialog', { name: 'What kind of card?' })
		.getByRole('button', { name: /Embedded page/ })
		.click();
	const dlg = page.getByRole('dialog', { name: 'New card' });
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('required', { exact: true })).toBeVisible();
	await dlg.getByLabel('URL').fill('javascript:alert(1)');
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await expect(dlg.getByText('must be an http:// or https:// address')).toBeVisible();
	await dlg.getByLabel('URL').fill('http://embed.test/panel');
	await dlg.getByLabel('Title').fill('Panel');
	await expect(dlg.getByLabel('Visible to guests')).not.toBeChecked();
	await dlg.getByRole('button', { name: 'Apply' }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	expect(await serverCards(request)).toMatchObject([
		{ type: 'embed', options: { title: 'Panel', url: 'http://embed.test/panel' } }
	]);
	expect((await serverCards(request))[0].options).not.toHaveProperty('public');
	await expect(page.locator('[data-testid="embed"] iframe')).toHaveAttribute(
		'src',
		'http://embed.test/panel'
	);
	expect(valueRequests).toEqual([]);
});

test.describe('in Spanish', () => {
	test.use({ locale: 'es-ES' });

	test('the picker and the form follow the interface language', async ({ page, request }) => {
		await seed(request, doc([]));
		await page.goto('/');
		await page.getByRole('button', { name: 'Editar', exact: true }).click();
		await page.getByRole('button', { name: '+ Añadir tarjeta' }).first().click();
		await page
			.getByRole('dialog', { name: '¿Qué tipo de tarjeta?' })
			.getByRole('button', { name: /Página incrustada/ })
			.click();
		await expect(page.getByLabel('Visible para invitados')).toBeVisible();
	});
});
