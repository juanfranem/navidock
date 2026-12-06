export type Health = { ok: true; version: string } | { ok: false };

/** Asks the backend whether it is up. Never throws. */
export async function fetchHealth(fetcher: typeof fetch = fetch): Promise<Health> {
	try {
		const res = await fetcher('/api/health');
		if (!res.ok) return { ok: false };
		const body = (await res.json()) as { status?: unknown; version?: unknown };
		if (body.status !== 'ok' || typeof body.version !== 'string') return { ok: false };
		return { ok: true, version: body.version };
	} catch {
		return { ok: false };
	}
}
