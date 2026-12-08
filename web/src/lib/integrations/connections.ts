// Pure helpers of the Connections dialog (M4d3, ADR 0023).
import type { SecretStatus } from '#lib/api/connections.js';
import type { CardSpec, ConnectionSpec, Field } from '#lib/api/integrations.js';
import type { SecretBinding, SecretChange } from '#lib/edit/editor.svelte.js';
import type { Connection, ConfigDocument, Problem } from '#lib/config/types.js';
import { validateOptions } from './fields.js';

/** The server's limits (internal/config). */
export const MAX_CONNECTIONS = 50;
const MAX_NAME = 100;

/**
 * The address a connection's secret is bound to: the origin of its url
 * field, or the spec's fixed origin; '' when the url is not valid yet.
 */
export function connectionOrigin(spec: ConnectionSpec, options: Record<string, unknown>): string {
	if (!spec.urlField) return spec.origin ?? '';
	const v = Object.hasOwn(options, spec.urlField) ? options[spec.urlField] : undefined;
	if (typeof v !== 'string') return '';
	try {
		const u = new URL(v.trim());
		return u.protocol === 'http:' || u.protocol === 'https:' ? u.origin : '';
	} catch {
		return '';
	}
}

/** Whether the key would travel unencrypted to this connection's address. */
export function plainHttp(spec: ConnectionSpec, options: Record<string, unknown>): boolean {
	return connectionOrigin(spec, options).startsWith('http:');
}

/** Whether a secret saved for `saved` still applies to `draft` (same rule as the server). */
export function sameBinding(spec: ConnectionSpec, draft: Connection, saved: Connection): boolean {
	return (
		draft.integration === saved.integration &&
		connectionOrigin(spec, draft.options) === connectionOrigin(spec, saved.options) &&
		(!draft.insecureTls || saved.insecureTls === true)
	);
}

/** What a key typed now for `draft` is bound to. */
export function bindingOf(spec: ConnectionSpec, draft: Connection): SecretBinding {
	return {
		integration: draft.integration,
		origin: connectionOrigin(spec, draft.options),
		insecureTls: draft.insecureTls === true
	};
}

/** Whether a key bound to `b` may be sent for `draft` (same rule as the server). */
function bindsTo(spec: ConnectionSpec, b: SecretBinding, draft: Connection): boolean {
	return (
		b.integration === draft.integration &&
		b.origin === connectionOrigin(spec, draft.options) &&
		(!draft.insecureTls || b.insecureTls)
	);
}

/**
 * What the user should know about a connection's key: waiting for Save
 * (pending, removing), saved and usable, saved for another address or
 * integration (other), none, or not known (loading, unknown).
 */
export type KeyState = 'pending' | 'removing' | 'saved' | 'other' | 'none' | 'loading' | 'unknown';

export function keyState(
	spec: ConnectionSpec,
	draft: Connection,
	saved: Connection | undefined,
	pending: SecretChange | undefined,
	status: SecretStatus | null | undefined
): KeyState {
	if (pending?.kind === 'set') return bindsTo(spec, pending.bound, draft) ? 'pending' : 'other';
	if (pending?.kind === 'remove') return 'removing';
	if (status === undefined) return 'loading';
	if (status === null) return 'unknown';
	if (!status.set) return 'none';
	// The server compares with the saved connection; the draft may differ.
	return status.matches && saved && sameBinding(spec, draft, saved) ? 'saved' : 'other';
}

/** Whether a key state needs the user's attention: a key for another address, or none when one is needed. */
export function keyWarning(spec: ConnectionSpec, state: KeyState): boolean {
	return state === 'other' || (state === 'none' && !spec.secret?.optional);
}

/** Problems of a connection form, with the server's paths (`name`, `options.<key>`). */
export function validateConnection(
	spec: ConnectionSpec,
	name: string,
	options: Record<string, unknown>
): Problem[] {
	const problems: Problem[] = [];
	if (name.trim() === '') problems.push({ path: 'name', code: 'required' });
	else if ([...name].length > MAX_NAME) problems.push({ path: 'name', code: 'too_long' });
	return [...problems, ...validateOptions(spec.fields, options, 'options')];
}

/** How many cards of the document name connection `id` in a connection field. */
export function usedBy(
	doc: ConfigDocument,
	id: string,
	lookup: (type: string) => { spec: CardSpec } | undefined
): number {
	let n = 0;
	for (const b of doc.boards)
		for (const s of b.sections)
			for (const c of s.cards) {
				const spec = lookup(c.type)?.spec;
				const opts = c.options as Record<string, unknown> | null;
				if (!spec || typeof opts !== 'object' || opts === null) continue;
				if (
					spec.fields.some(
						(f) => f.type === 'connection' && Object.hasOwn(opts, f.key) && opts[f.key] === id
					)
				)
					n++;
			}
	return n;
}

/**
 * The problems of a card's connection fields against the draft's connections,
 * as the server reports them: a field accepts the connections of
 * `field.integration`, else of the card's own integration (`own`), else
 * `unknown_connection`; and a card whose connection fields all name an
 * integration and are all optional needs at least one of them (`required`
 * on each, ADR 0060).
 */
export function connectionProblems(
	fields: Field[],
	options: Record<string, unknown>,
	conns: readonly { id: string; integration: string }[],
	own: string
): Problem[] {
	const problems: Problem[] = [];
	const named = fields.filter((f) => f.type === 'connection' && f.integration);
	const filled = (f: Field) => typeof options[f.key] === 'string' && options[f.key] !== '';
	for (const f of fields) {
		const v = options[f.key];
		if (f.type !== 'connection' || typeof v !== 'string' || v === '') continue;
		const want = f.integration ?? own;
		if (!conns.some((c) => c.id === v && c.integration === want))
			problems.push({ path: `options.${f.key}`, code: 'unknown_connection' });
	}
	if (named.length > 0 && named.every((f) => !f.required && !filled(f)))
		for (const f of named) problems.push({ path: `options.${f.key}`, code: 'required' });
	return problems;
}
