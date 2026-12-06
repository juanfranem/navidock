import type { APIRequestContext } from '@playwright/test';
import { readFileSync } from 'node:fs';
import path from 'node:path';

export function fixture(name: string): string {
	return readFileSync(path.join(import.meta.dirname, 'fixtures', name), 'utf8');
}

/** Replaces the server's config with body (a JSON string). */
export async function seed(request: APIRequestContext, body: string): Promise<void> {
	const current = await request.get('/api/config');
	const etag = current.headers()['etag'];
	const res = await request.put('/api/config', {
		data: body,
		headers: { 'Content-Type': 'application/json', 'If-Match': etag }
	});
	if (!res.ok()) throw new Error(`seed failed: ${res.status()} ${await res.text()}`);
}
