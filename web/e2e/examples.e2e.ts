import { readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, openSettings, test } from './helpers';

// M10d: the example dashboards (examples/dashboards/*.json) import through
// Import config and show their board with cards that are not set up yet. The
// other two files are covered by the Go test over the folder.

const FILE = path.join(import.meta.dirname, '../../examples/dashboards/media.json');

interface Example {
	boards: { title: string; sections: { title: string; cards: { type: string }[] }[] }[];
}

test('an example dashboard imports and shows cards waiting for their keys', async ({ page }) => {
	const raw = readFileSync(FILE, 'utf8');
	const example = JSON.parse(raw) as Example;
	const cards = example.boards[0].sections.flatMap((s) => s.cards);
	const integrations = cards.filter((c) => c.type !== 'link' && c.type !== 'note');

	await openSettings(page);
	await expect(page.getByRole('button', { name: 'Import config' })).toBeEnabled();
	await page.getByTestId('import-file').setInputFiles({
		name: 'media.json',
		mimeType: 'application/json',
		buffer: Buffer.from(raw)
	});
	const dialog = page.getByRole('dialog', { name: 'Replace the whole dashboard?' });
	await dialog.getByRole('button', { name: 'Replace dashboard' }).click();
	await expect(page.getByTestId('import-notice')).toContainText('Dashboard imported.');
	await page.goto('/');

	// The board and every section are there, and no error dialog opened.
	for (const section of example.boards[0].sections) {
		await expect(page.getByRole('heading', { name: section.title, exact: true })).toBeVisible();
	}
	await expect(page.getByTestId('integration')).toHaveCount(integrations.length);
	// Without a key each card says so (or cannot reach the placeholder host).
	await expect(page.getByTestId('integration-loading')).toHaveCount(0);
	await expect(page.getByTestId('integration-error')).toHaveCount(integrations.length);
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(page.getByRole('alertdialog')).toHaveCount(0);
});
