import { getConfig, putConfig, type ApiError, type ConfigResult } from '#lib/api/config.js';
import type { ConfigDocument } from './types.js';

type Status = 'loading' | 'ready' | 'error';

/** The dashboard document shared by every page, loaded once on start. */
class ConfigState {
	doc = $state<ConfigDocument | null>(null);
	status = $state<Status>('loading');
	/** Exact body of the last GET/PUT, used for export. */
	raw = '';
	etag = '';

	async load(): Promise<void> {
		this.status = 'loading';
		const res = await getConfig();
		if (res.ok) this.accept(res);
		else this.status = 'error';
	}

	/** Replaces the whole document; returns the error, or null on success. */
	async replace(doc: ConfigDocument): Promise<ApiError | null> {
		const res = await putConfig(doc, this.etag);
		if (!res.ok) return res.error;
		this.accept(res);
		return null;
	}

	/** Takes a successful GET/PUT result as the current document. */
	accept(res: Extract<ConfigResult, { ok: true }>) {
		this.doc = res.doc;
		this.raw = res.raw;
		this.etag = res.etag;
		this.status = 'ready';
	}
}

export const configState = new ConfigState();
