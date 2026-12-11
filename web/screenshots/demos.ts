import { mkdirSync } from 'node:fs';
import path from 'node:path';
import type { Locator, Page } from '@playwright/test';
import { expect, seed, test } from '../e2e/helpers';
import { board, fillSecrets, guard, NOW, settled } from './lib';

// The documentation demos (ADR 0056): one test per recording of the real
// interface, on the same demo board and canned answers as the screenshots
// (lib.ts). Each test writes test-results/demos/<name>.webm; encode.mjs turns
// those into the GIF and MP4 files of docs/images/. Run both with
// `npm run demos` after `npm run build`.
//
// The waits named `beat` are pacing for the viewer, not waits for the page:
// every state the script depends on is still checked with expect().

const RAW = path.join(import.meta.dirname, '../test-results/demos');
/** The size of the short looping demos (shown as GIFs at this size). */
const CLIP = { width: 960, height: 600 };
/** The size of the product tour video. */
const TOUR = { width: 1280, height: 800 };

const beat = (page: Page, ms = 500) => page.waitForTimeout(ms);

/** Records what `scene` does into RAW/<name>.webm, with a visible pointer. */
async function record(page: Page, name: string, scene: () => Promise<void>) {
	mkdirSync(RAW, { recursive: true });
	const size = page.viewportSize()!;
	await page.screencast.start({ path: path.join(RAW, `${name}.webm`), size, quality: 100 });
	// Only the pointer: no action titles, no element highlights.
	await page.screencast.showActions({ cursor: 'pointer', style: { title: 'display: none' } });
	try {
		await scene();
	} finally {
		await page.screencast.stop();
	}
}

/** Moves the pointer to the middle of `target`, slowly enough to follow. */
async function pointAt(page: Page, target: Locator) {
	const box = (await target.boundingBox())!;
	await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 12 });
}

/** Drags `from` to a point inside `to` (fractions of its box), at viewing speed. */
async function drag(page: Page, from: Locator, to: Locator, fx: number, fy: number) {
	const a = (await from.boundingBox())!;
	const b = (await to.boundingBox())!;
	await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2, { steps: 12 });
	await page.mouse.down();
	await page.mouse.move(a.x + a.width / 2 + 8, a.y + a.height / 2 + 8, { steps: 4 });
	await page.mouse.move(b.x + b.width * fx, b.y + b.height * fy, { steps: 40 });
	await beat(page, 300);
	await page.mouse.up();
}

/** Scrolls the page by `dy` pixels in small steps. */
async function scroll(page: Page, dy: number) {
	const steps = Math.ceil(Math.abs(dy) / 24);
	for (let i = 0; i < steps; i++) {
		await page.mouse.wheel(0, dy / steps);
		await page.waitForTimeout(16);
	}
}

async function edit(page: Page) {
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const toolbar = page.getByRole('toolbar', { name: 'Edit mode' });
	await expect(toolbar).toBeVisible();
	return toolbar;
}

async function save(page: Page) {
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('toolbar', { name: 'Edit mode' })).toHaveCount(0);
	await settled(page);
}

const handle = (page: Page, label: string) =>
	page.getByRole('button', { name: `Move ${label}`, exact: true });

let blocked: string[] = [];

test.use({
	locale: 'en-US',
	timezoneId: 'UTC',
	colorScheme: 'light',
	viewport: CLIP,
	deviceScaleFactor: 1
});

test.beforeEach(async ({ page, context, request, baseURL }) => {
	const origin = new URL(baseURL!).origin;
	blocked = await guard(context, origin);
	await page.clock.setFixedTime(NOW);
	await seed(request, board(origin));
});

test.afterEach(() => {
	expect(blocked, 'requests that would leave the server or reach an upstream').toEqual([]);
});

test('demo-edit', async ({ page }) => {
	await page.goto('/');
	await settled(page);
	await record(page, 'demo-edit', async () => {
		await beat(page, 900);
		await edit(page);
		await beat(page);

		// Reorder: the Radarr card goes above the Jellyfin one.
		await drag(page, handle(page, 'Radarr: queue'), handle(page, 'Jellyfin: now playing'), 0.5, 0);
		await beat(page);

		// Resize: drag the Radarr card's corner one square wider.
		const corner = await page
			.getByRole('button', { name: 'Resize Radarr: queue', exact: true })
			.boundingBox();
		if (corner) {
			const x = corner.x + corner.width / 2;
			const y = corner.y + corner.height / 2;
			await page.mouse.move(x, y);
			await page.mouse.down();
			await page.mouse.move(x + 90, y, { steps: 12 });
			await beat(page, 250);
			await page.mouse.up();
		}

		// Add a link card.
		await page.getByRole('button', { name: '+ Add card' }).first().click();
		const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
		await expect(kinds).toBeVisible();
		await beat(page, 1100);
		await kinds.getByRole('button', { name: /^Link/ }).click();
		const card = page.getByRole('dialog', { name: 'New card' });
		await card.getByLabel('Label').pressSequentially('Grafana', { delay: 60 });
		await card.getByLabel('URL', { exact: true }).pressSequentially('http://grafana.lan', {
			delay: 35
		});
		await beat(page);
		await card.getByRole('button', { name: 'Apply' }).click();
		await expect(card).toHaveCount(0);
		await beat(page);
		await save(page);
		// End where the loop starts: at the top, with the new card in view.
		await page.evaluate(() => scrollTo({ top: 0, behavior: 'smooth' }));
		await beat(page, 1800);
	});
});

test('demo-theme', async ({ page }) => {
	await page.goto('/');
	await settled(page);
	await record(page, 'demo-theme', async () => {
		await beat(page, 900);
		await page.getByRole('link', { name: 'Settings', exact: true }).click();
		await page
			.getByRole('navigation', { name: 'Settings sections' })
			.getByRole('link', { name: 'Appearance' })
			.click();
		const dlg = page.getByRole('main');
		await expect(dlg.getByRole('heading', { level: 1, name: 'Appearance' })).toBeVisible();
		await beat(page, 900);
		await dlg.getByRole('radio', { name: 'Dark' }).check();
		await beat(page, 1100);
		const accent = dlg
			.getByRole('group', { name: 'Dark colours' })
			.getByLabel('Accent', { exact: true });
		await pointAt(page, accent);
		await accent.fill('#f59e0b');
		await beat(page, 1100);
		await beat(page);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await beat(page, 1800);
	});
});

test.describe('tour', () => {
	// The chapter titles are Playwright overlays styled with an inline <style>,
	// which NaviDock's Content-Security-Policy rightly blocks: lifted for this
	// recording only. The page itself is unchanged.
	test.use({ viewport: TOUR, bypassCSP: true });

	test('tour', async ({ page, request }) => {
		await fillSecrets(request);
		await page.goto('/');
		await settled(page);
		await record(page, 'tour', async () => {
			const chapter = async (title: string, description: string) => {
				await page.screencast.showChapter(title, { description, duration: 2200 });
				await beat(page, 2400);
			};

			await chapter('NaviDock', 'A lightweight, self-hosted dashboard for your homelab');
			await beat(page, 1200);
			await pointAt(page, page.getByRole('heading', { name: 'Jellyfin: now playing' }));
			await beat(page);
			await pointAt(page, page.getByRole('heading', { name: 'Home Assistant entities' }));
			await beat(page);
			await scroll(page, 240);
			await beat(page, 1400);
			await scroll(page, -240);

			await chapter('Edit in the browser', 'Boards, sections and cards, with drag and drop');
			const toolbar = await edit(page);
			await beat(page);
			await drag(
				page,
				handle(page, 'Radarr: queue'),
				handle(page, 'Jellyfin: now playing'),
				0.5,
				0
			);
			await beat(page);
			await page.getByRole('button', { name: '+ Add card' }).first().click();
			const kinds = page.getByRole('dialog', { name: 'What kind of card?' });
			await expect(kinds).toBeVisible();
			await beat(page, 1400);
			await kinds.locator('button.svc[data-service-id="jellyfin"]').click();
			await expect(kinds.locator('button.card').first()).toBeVisible();
			await beat(page, 1800);
			await page.keyboard.press('Escape');
			await expect(kinds).toHaveCount(0);

			await chapter('Connect your services', 'Keys stay on the server, out of the config');
			await toolbar.getByRole('link', { name: 'Settings', exact: true }).click();
			const menu = page.getByRole('navigation', { name: 'Settings sections' });
			await menu.getByRole('link', { name: 'Connections' }).click();
			const yours = page.getByRole('region', { name: 'Your connections' });
			await expect(yours.getByTestId('service-tile').first()).toBeVisible();
			await beat(page, 2400);

			await chapter('Make it yours', 'Light and dark themes, a colour editor, custom CSS');
			await menu.getByRole('link', { name: 'Appearance' }).click();
			const theme = page.getByRole('main');
			await expect(theme.getByRole('heading', { level: 1, name: 'Appearance' })).toBeVisible();
			await beat(page, 1000);
			await theme.getByRole('radio', { name: 'Dark' }).check();
			await beat(page, 1400);
			await page.getByRole('button', { name: 'Save', exact: true }).click();
			await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
			await beat(page, 2000);

			await chapter('One small binary, no database', 'github.com/juanfranem/navidock');
		});
	});
});
