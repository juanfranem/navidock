import { expect, test, type Page } from '@playwright/test';

// The documentation site check (ADR 0056): opens the built site the way a
// reader does. Every page of the navigation must open with its images and
// diagrams; nothing here names a page, so a new page is covered as soon as
// it is in the navigation of zensical.toml.

/** The pages of the site's navigation, as paths ("/", "/user/install/"…). */
async function navPages(page: Page): Promise<string[]> {
	await page.goto('/');
	const hrefs = await page
		.locator('nav.md-nav--primary a.md-nav__link[href]')
		.evaluateAll((links) => links.map((a) => (a as HTMLAnchorElement).href));
	const origin = new URL(page.url()).origin;
	const paths = hrefs
		.map((h) => new URL(h))
		.filter((u) => u.origin === origin)
		.map((u) => u.pathname);
	return [...new Set(['/', ...paths])];
}

/** The Mermaid sources of a page, read from the HTML the server sends. */
async function diagramSources(page: Page, path: string): Promise<string[]> {
	const html = await (await page.request.get(path)).text();
	const blocks = html.match(/<pre class="mermaid"><code>[\s\S]*?<\/code><\/pre>/g) ?? [];
	return page.evaluate(
		(found) =>
			found.map((b) => new DOMParser().parseFromString(b, 'text/html').body.textContent ?? ''),
		blocks
	);
}

/** Waits until every one of the `expected` diagrams of the page is drawn. */
async function diagramsDrawn(page: Page, expected: number) {
	if (expected === 0) return;
	// The theme replaces each <pre class="mermaid"> with a drawn <div class="mermaid">.
	await expect(page.locator('pre.mermaid')).toHaveCount(0, { timeout: 30_000 });
	const drawn = page.locator('div.mermaid');
	await expect(drawn).toHaveCount(expected);
	for (const d of await drawn.all()) {
		const box = await d.boundingBox();
		expect(box && box.height > 40 && box.width > 40, 'a diagram is drawn').toBeTruthy();
	}
}

test('every page of the navigation opens with its images and diagrams', async ({ page }) => {
	test.setTimeout(240_000);
	const failed: string[] = [];
	page.on('response', (r) => {
		if (new URL(r.url()).origin === new URL(page.url() || r.url()).origin && r.status() >= 400)
			failed.push(`${r.status()} ${r.url()}`);
	});
	const pages = await navPages(page);
	expect(pages.length, 'pages in the navigation').toBeGreaterThan(10);
	let diagrams = 0;

	for (const path of pages) {
		await test.step(path, async () => {
			const sources = await diagramSources(page, path);
			const res = await page.goto(path);
			expect(res?.ok(), `${path} opens`).toBeTruthy();
			await expect(page.locator('article h1').first()).toBeVisible();

			// Every image decodes (the PNG and GIF files of docs/images).
			await page.waitForLoadState('load');
			const broken = await page.locator('article img').evaluateAll((imgs) =>
				Promise.all(
					imgs.map(async (el) => {
						const img = el as HTMLImageElement;
						if (!img.complete) await new Promise((r) => (img.onload = img.onerror = r));
						return img.naturalWidth > 0 ? null : img.currentSrc || img.src;
					})
				).then((r) => r.filter(Boolean))
			);
			expect(broken, `images of ${path}`).toEqual([]);

			// Every diagram is valid for the Mermaid the site loads, and drawn.
			if (sources.length > 0) {
				await page.waitForFunction(() => 'mermaid' in window, null, { timeout: 30_000 });
				const errors = await page.evaluate(async (texts) => {
					const mermaid = (window as unknown as { mermaid: { parse(t: string): Promise<unknown> } })
						.mermaid;
					const out: string[] = [];
					for (const t of texts) {
						try {
							await mermaid.parse(t);
						} catch (e) {
							out.push(`${String(e).slice(0, 300)}
${t.slice(0, 120)}`);
						}
					}
					return out;
				}, sources);
				expect(errors, `diagrams of ${path}`).toEqual([]);
			}
			await diagramsDrawn(page, sources.length);
			diagrams += sources.length;
		});
	}
	expect(failed, 'requests of the site that failed').toEqual([]);
	expect(diagrams, 'diagrams found in the site').toBeGreaterThan(0);
});

test('the landing page video is a playable file', async ({ page }) => {
	await page.goto('/');
	const video = page.locator('article video');
	await expect(video).toHaveCount(1);
	const src = await video.locator('source').getAttribute('src');
	const res = await page.request.get(new URL(src!, page.url()).href);
	expect(res.ok()).toBeTruthy();
	expect(res.headers()['content-type']).toBe('video/mp4');
	// An MP4 file starts with a box whose type is "ftyp".
	expect((await res.body()).subarray(4, 8).toString('latin1')).toBe('ftyp');
	const poster = await video.getAttribute('poster');
	expect((await page.request.get(new URL(poster!, page.url()).href)).ok()).toBeTruthy();
});

for (const scheme of ['light', 'dark'] as const) {
	test(`diagrams are drawn in the ${scheme} theme`, async ({ page }) => {
		await page.emulateMedia({ colorScheme: scheme });
		const path = '/about/how-it-works/';
		const sources = await diagramSources(page, path);
		await page.goto(path);
		await expect(page.locator('body')).toHaveAttribute(
			'data-md-color-scheme',
			scheme === 'dark' ? 'slate' : 'default'
		);
		expect(sources.length).toBeGreaterThan(3);
		await diagramsDrawn(page, sources.length);
	});
}

test.describe('on a phone', () => {
	test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });

	test('pages do not scroll sideways', async ({ page }) => {
		for (const path of ['/', '/user/tour/', '/user/integrations/', '/about/how-it-works/']) {
			const sources = await diagramSources(page, path);
			await page.goto(path);
			await diagramsDrawn(page, sources.length);
			const overflow = await page.evaluate(
				() => document.documentElement.scrollWidth - document.documentElement.clientWidth
			);
			expect(overflow, `${path} is wider than the screen`).toBeLessThanOrEqual(1);
		}
	});
});

// M16a: the integrations overview has a filter box that hides tiles (and the
// headings left empty) whose text does not contain the query.
test('the integrations overview filters its tiles', async ({ page }) => {
	await page.goto('/user/integrations/');
	const box = page.getByRole('searchbox', { name: /find an integration/i });
	await expect(box).toBeVisible();
	const tiles = page.locator('.grid.cards li');
	const total = await tiles.count();
	expect(total).toBeGreaterThan(30);
	await box.fill('PIHOLE.summary');
	await expect(tiles.filter({ visible: true })).toHaveCount(1);
	await expect(page.getByRole('heading', { name: /^Network/ })).toBeVisible();
	// The category heading, not the "Downloads (qBittorrent, …)" short section below.
	await expect(page.getByRole('heading', { name: /^Downloads(?! \()/ })).toBeHidden();
	await box.fill('');
	await expect(tiles.filter({ visible: true })).toHaveCount(total);
	await expect(page.getByRole('heading', { name: /^Downloads(?! \()/ })).toBeVisible();
	// Other pages get no filter box.
	await page.goto('/user/integrations/pihole/');
	await expect(page.locator('#integrations-filter')).toHaveCount(0);
});
