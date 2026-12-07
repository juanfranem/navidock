import { getConfig, putConfig } from '#lib/api/config.js';
import { configState } from '#lib/config/state.svelte.js';
import type { ConfigDocument, Problem } from '#lib/config/types.js';

export type SaveFailure =
	| { kind: 'stale' }
	/** Login is on and this browser is not signed in (or no longer). */
	| { kind: 'unauthenticated' }
	/** `sent` is the document the problem paths refer to (the draft may change after). */
	| { kind: 'invalid'; problems: Problem[]; sent: ConfigDocument }
	| { kind: 'http'; status: number };

/**
 * A draft copy of the whole document. Every edit replaces the draft; nothing
 * reaches the server until save(), which sends one PUT with the ETag the
 * draft was based on.
 */
export class Editor {
	draft = $state() as ConfigDocument;
	failure = $state<SaveFailure | null>(null);
	saving = $state(false);
	#base: string;
	#etag: string;
	readonly dirty = $derived.by(() => JSON.stringify(this.draft) !== this.#base);

	constructor(doc: ConfigDocument, etag: string) {
		this.draft = structuredClone(doc);
		this.#base = JSON.stringify(doc);
		this.#etag = etag;
	}

	/** Edits a copy of the draft (in place or by returning a new document). */
	apply(edit: (doc: ConfigDocument) => ConfigDocument | void): void {
		// structuredClone: the draft can be a plain object (no proxy) outside the browser.
		const copy = structuredClone($state.snapshot(this.draft));
		this.draft = edit(copy) ?? copy;
	}

	/** Saves the draft; true on success (configState then holds it). */
	async save(): Promise<boolean> {
		this.saving = true;
		const sent = $state.snapshot(this.draft);
		const res = await putConfig(sent, this.#etag);
		this.saving = false;
		if (res.ok) {
			configState.accept(res);
			this.failure = null;
			return true;
		}
		const e = res.error;
		if (e.kind === 'stale' || e.kind === 'unauthenticated') this.failure = { kind: e.kind };
		else if (e.kind === 'invalid')
			this.failure = {
				kind: 'invalid',
				problems: e.details.length ? e.details : [{ path: '', code: e.code }],
				sent
			};
		else this.failure = { kind: 'http', status: e.status };
		return false;
	}

	/** After a conflict: take the server's current ETag and save the draft over it. */
	async overwrite(): Promise<boolean> {
		const res = await getConfig();
		if (!res.ok) {
			const e = res.error;
			this.failure =
				e.kind === 'unauthenticated'
					? e
					: { kind: 'http', status: e.kind === 'http' ? e.status : 0 };
			return false;
		}
		this.#etag = res.etag;
		return this.save();
	}
}
