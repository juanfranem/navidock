import { getConfig, putConfig } from '#lib/api/config.js';
import { deleteSecret, putSecret, type ConnectionError } from '#lib/api/connections.js';
import { framesAdded } from '#lib/components/cards/embed.js';
import { configState } from '#lib/config/state.svelte.js';
import type { ConfigDocument, Problem } from '#lib/config/types.js';

export type SaveFailure =
	| { kind: 'stale' }
	/** Login is on and this browser is not signed in (or no longer). */
	| { kind: 'unauthenticated' }
	/** `sent` is the document the problem paths refer to (the draft may change after). */
	| { kind: 'invalid'; problems: Problem[]; sent: ConfigDocument }
	| { kind: 'http'; status: number }
	/** The document was saved, but connection's secret change was not (it stays pending). */
	| { kind: 'secret'; connection: string; error: ConnectionError };

/**
 * A connection's secret change waiting for save() (M4d3). `bound` is what
 * the key was typed for; once the draft points elsewhere it no longer
 * applies, as a saved key would not (ADR 0023).
 */
export type SecretChange =
	{ kind: 'set'; value: string; bound: SecretBinding } | { kind: 'remove' };

export interface SecretBinding {
	integration: string;
	origin: string;
	insecureTls: boolean;
}

/**
 * A draft copy of the whole document. Every edit replaces the draft; nothing
 * reaches the server until save(), which sends one PUT with the ETag the
 * draft was based on, then each pending secret change.
 */
export class Editor {
	draft = $state() as ConfigDocument;
	failure = $state<SaveFailure | null>(null);
	saving = $state(false);
	/** A saved embed card frames an origin this page's policy does not list: reload. */
	framesAdded = false;
	#base: string;
	#etag: string;
	// Secret values live only here: never in the draft, its snapshots or
	// storage. A plain Map; the counter is what makes `dirty` react.
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- deliberately not reactive: values must not reach $state snapshots
	#secrets = new Map<string, SecretChange>();
	#secretCount = $state(0);
	readonly dirty = $derived.by(
		() => this.#secretCount > 0 || JSON.stringify(this.draft) !== this.#base
	);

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

	/** Sets (or, with null, cancels) the pending secret change of a connection. */
	setSecret(connection: string, change: SecretChange | null): void {
		if (change) this.#secrets.set(connection, change);
		else this.#secrets.delete(connection);
		this.#secretCount = this.#secrets.size;
	}

	/** The pending secret change of a connection, if any. */
	pendingSecret(connection: string): SecretChange | undefined {
		void this.#secretCount; // re-read when changes are set or sent
		return this.#secrets.get(connection);
	}

	/** Saves the draft, then the pending secrets; true when all of it is saved. */
	async save(): Promise<boolean> {
		this.saving = true;
		try {
			return (await this.#saveDocument()) && (await this.#saveSecrets());
		} finally {
			this.saving = false;
		}
	}

	async #saveDocument(): Promise<boolean> {
		const sent = $state.snapshot(this.draft);
		const res = await putConfig(sent, this.#etag);
		if (res.ok) {
			configState.accept(res);
			// The policy of this page was set when it loaded (ADR 0084).
			if (framesAdded(JSON.parse(this.#base) as ConfigDocument, sent)) this.framesAdded = true;
			this.#base = JSON.stringify(sent);
			this.#etag = res.etag;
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

	// After the document: a secret is bound to the saved connection, so its
	// connection must exist on the server first (ADR 0023).
	async #saveSecrets(): Promise<boolean> {
		const saved = (this.draft.connections ?? []).map((c) => c.id);
		for (const [id, change] of [...this.#secrets]) {
			if (!saved.includes(id)) {
				this.setSecret(id, null); // its connection was deleted
				continue;
			}
			const res =
				change.kind === 'set' ? await putSecret(id, change.value) : await deleteSecret(id);
			if (!res.ok) {
				this.failure = { kind: 'secret', connection: id, error: res.error };
				return false;
			}
			this.setSecret(id, null);
		}
		this.failure = null;
		return true;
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
		// The guest copy means this browser lost write access: never save
		// over its ETag (ADR 0049).
		if (res.redacted) {
			this.failure = { kind: 'unauthenticated' };
			return false;
		}
		this.#etag = res.etag;
		return this.save();
	}
}
