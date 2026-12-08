import { getConfig, putConfig, type ApiError, type ConfigResult } from '#lib/api/config.js';
import type { ConfigDocument } from './types.js';

/** 'unauthenticated': login is on and this visitor may not view (401). */
type Status = 'loading' | 'ready' | 'error' | 'unauthenticated';

/** The dashboard document shared by every page, loaded once on start. */
class ConfigState {
	doc = $state<ConfigDocument | null>(null);
	status = $state<Status>('loading');
	/** Exact body of the last GET/PUT, used for export. */
	raw = '';
	etag = '';
	/**
	 * The server sent the guest copy (ADR 0049): read-only, never edited,
	 * saved or exported.
	 */
	redacted = $state(false);
	/**
	 * The page's Content-Security-Policy was sent with the page and depends on
	 * the "load icons from other sites" setting (ADR 0011). When a save or an
	 * import changes that setting, the page must be reloaded to get the
	 * matching policy; the layout does it once edit mode is closed.
	 */
	needsReload = $state(false);
	/**
	 * Whether this page's CSP lets images load from other sites: decided by the
	 * setting at the first load, and fixed until the page is reloaded.
	 */
	remoteImagesAllowed = $state(true);

	async load(): Promise<void> {
		this.status = 'loading';
		const res = await getConfig();
		if (res.ok) this.accept(res);
		else this.status = res.error.kind === 'unauthenticated' ? 'unauthenticated' : 'error';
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
		const blocked = (d: ConfigDocument | null) => d?.settings?.blockRemoteIcons === true;
		if (!this.doc) this.remoteImagesAllowed = !blocked(res.doc);
		else if (blocked(this.doc) !== blocked(res.doc)) this.needsReload = true;
		this.doc = res.doc;
		this.raw = res.raw;
		this.etag = res.etag;
		this.redacted = res.redacted;
		this.status = 'ready';
	}
}

export const configState = new ConfigState();
