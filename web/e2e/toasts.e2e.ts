import type { Page } from '@playwright/test';
import { expect, fixture, openSettings, seed, test } from './helpers';

// Toasts (M22l AC8): motion tokens, reduced motion, never over the Save bar.
test.use({ locale: 'en-US' });

test.beforeEach(async ({ request }) => {
	await seed(request, fixture('config.json'));
});

const save = (page: Page) => page.getByRole('button', { name: 'Save', exact: true });

/** Edit mode with a failed save: an error toast and the Save bar both on screen. */
async function failedSave(page: Page) {
	await page.goto('/');
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await page.getByRole('button', { name: 'Move board right' }).click();
	await page.route('/api/config', (route) =>
		route.request().method() === 'PUT'
			? route.fulfill({ status: 500, json: { error: 'boom' } })
			: route.fallback()
	);
	await save(page).click();
	await expect(page.getByTestId('toasts-error')).toContainText('Saving failed (HTTP 500).');
}

/** The toasts still in the page one frame after closing the first. */
async function leftOneFrameAfterClose(page: Page): Promise<number> {
	return page.getByTestId('toasts-error').evaluate(async (region) => {
		region.querySelector('button')!.click();
		await new Promise((r) => requestAnimationFrame(() => r(null)));
		return region.querySelectorAll('.toast').length;
	});
}

test.describe('motion on', () => {
	test.use({ reducedMotion: 'no-preference', viewport: { width: 1440, height: 900 } });

	test('a closed toast fades out instead of vanishing', async ({ page }) => {
		await failedSave(page);
		expect(await leftOneFrameAfterClose(page)).toBe(1);
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
	});
});

test.describe('reduced motion', () => {
	test.use({ reducedMotion: 'reduce', viewport: { width: 1440, height: 900 } });

	test('a closed toast is gone at once', async ({ page }) => {
		await failedSave(page);
		expect(await leftOneFrameAfterClose(page)).toBe(0);
	});
});

test.describe('keyboard and pointer', () => {
	test.use({ viewport: { width: 1440, height: 900 } });

	test('closing with the keyboard gives the focus back', async ({ page }) => {
		await failedSave(page);
		await save(page).focus();
		const close = page.getByTestId('toasts-error').getByRole('button');
		await close.focus();
		await page.keyboard.press('Enter');
		await expect(page.getByTestId('toasts-error')).toBeEmpty();
		await expect(save(page)).toBeFocused();
	});

	test('a toast with the focus stays when the pointer leaves it', async ({ page }) => {
		await page.clock.install();
		await failedSave(page);
		const toast = page.getByTestId('toasts-error').locator('.toast');
		await page.getByTestId('toasts-error').getByRole('button').focus();
		await toast.hover();
		await page.mouse.move(5, 5);
		await page.clock.runFor(20000);
		await expect(toast).toHaveCount(1);
	});
});

for (const [name, viewport] of [
	['desktop', { width: 1440, height: 900 }],
	['phone', { width: 375, height: 667 }]
] as const) {
	test.describe(`never covers the Save bar on ${name}`, () => {
		test.use({ viewport });

		test('in edit mode', async ({ page }) => {
			await failedSave(page);
			const toast = (await page.getByTestId('toasts-error').locator('.toast').boundingBox())!;
			const bar = (await save(page).boundingBox())!;
			expect(toast.y + toast.height <= bar.y || bar.y + bar.height <= toast.y).toBe(true);
		});

		test('on the settings page', async ({ page }) => {
			await openSettings(page, 'appearance');
			await page
				.getByRole('group', { name: 'Light colours' })
				.getByLabel('Background', { exact: true })
				.fill('#ff0000');
			await save(page).click();
			await expect(page.getByTestId('toasts-ok')).toContainText('Saved');
			const toast = (await page.getByTestId('toasts-ok').locator('.toast').boundingBox())!;
			const bar = (await save(page).boundingBox())!;
			expect(toast.y + toast.height <= bar.y || bar.y + bar.height <= toast.y).toBe(true);
		});
	});
}
