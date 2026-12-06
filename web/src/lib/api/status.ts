/** One card's reachability, as served by GET /api/status. */
export interface StatusResult {
	state: 'up' | 'down';
	code?: number;
	latencyMs: number;
	checkedAt: string;
}

export type StatusMap = Record<string, StatusResult>;

/** GET /api/status for the given card ids; null on any failure. Never throws. */
export async function getStatus(
	ids: string[],
	fetcher: typeof fetch = fetch
): Promise<StatusMap | null> {
	if (ids.length === 0) return {};
	try {
		const res = await fetcher(`/api/status?cards=${ids.map(encodeURIComponent).join(',')}`, {
			cache: 'no-store'
		});
		return res.ok ? ((await res.json()) as StatusMap) : null;
	} catch {
		return null;
	}
}
