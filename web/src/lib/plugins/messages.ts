import { addMessages, type MessageKey } from '#lib/i18n/index.js';
import type {
	PluginError,
	PreviewCard,
	PreviewConnection,
	SavedPlacement,
	SecretPlacement,
	Texts
} from './api.js';
import en from './i18n/en.json';
import es from './i18n/es.json';

// The plugins.* messages load with the plugins dialog, not with the page (M8e AC8).
addMessages({ en, es });

export type Message = { key: MessageKey; params?: Record<string, string | number> };

/** Error codes of the plugin routes with their own message (M8d). */
export const ERROR_CODES = [
	'login_required',
	'unauthenticated',
	'source_not_found',
	'version_not_found',
	'not_installed',
	'digest_changed',
	'already_installed',
	'id_taken',
	'too_many',
	'no_previous',
	'not_newer',
	'busy',
	'invalid_source',
	'invalid_request',
	'invalid_plugin',
	'no_compatible_version',
	'github_rate_limited',
	'github_unavailable',
	'download_blocked',
	'digest_mismatch'
] as const;

/**
 * Codes of package problems, refused versions and plugins that failed to
 * load (internal/plugin, internal/integration).
 */
export const PROBLEM_CODES = [
	'too_large',
	'invalid_json',
	'unsupported_format',
	'unknown_field',
	'required',
	'invalid_format',
	'version_mismatch',
	'unsupported_contract',
	'host_too_old',
	'unsupported_runtime',
	'id_taken',
	'too_long',
	'invalid_text',
	'invalid_key',
	'invalid_source',
	'too_many',
	'out_of_range',
	'invalid_host',
	'host_not_permitted',
	'invalid_url',
	'invalid_template',
	'unknown_option',
	'invalid_option_type',
	'invalid_placement',
	'denied_header',
	'invalid_expression',
	'each_not_allowed',
	'stat_not_allowed',
	'unsupported_view',
	'missing_label',
	'unknown_type',
	'invalid_default',
	'duplicate',
	'checksum_mismatch',
	'missing_package',
	'id_mismatch',
	'not_loaded',
	'unsupported_feature'
] as const;

const has = (list: readonly string[], code: string) => list.includes(code);

/** The message for a failed plugin call; `locale` formats the rate-limit reset time. */
export function pluginErrorMessage(error: PluginError, locale: string): Message {
	if (error.kind === 'network') return { key: 'plugins.error.network' };
	if (error.code === 'github_rate_limited' && error.resetAt) {
		const at = new Date(error.resetAt);
		if (!Number.isNaN(at.getTime()))
			return {
				key: 'plugins.error.github_rate_limited_until',
				params: { time: at.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' }) }
			};
	}
	if (has(ERROR_CODES, error.code)) return { key: `plugins.error.${error.code}` as MessageKey };
	if (error.status === 401) return { key: 'plugins.error.unauthenticated' };
	if (error.status === 403) return { key: 'plugins.error.forbidden' };
	return { key: 'plugins.error.unknown', params: { status: error.status } };
}

/** The message for a problem, refusal or load code; unknown codes are shown as they are. */
export function problemMessage(code: string): Message {
	return has(PROBLEM_CODES, code)
		? { key: `plugins.problem.${code}` as MessageKey }
		: { key: 'plugins.problem.unknown', params: { code } };
}

/**
 * A plugin text in `locale`, then English, then `fallback` (Q2 = A: callers
 * render it as text only).
 */
export function pluginText(
	texts: Texts | undefined,
	key: string | undefined,
	locale: string,
	fallback: string
): string {
	if (!texts || !key) return fallback;
	for (const loc of [locale, 'en']) {
		const t = Object.hasOwn(texts, loc) ? texts[loc] : undefined;
		if (t && Object.hasOwn(t, key)) return t[key];
	}
	return fallback;
}

type Translate = (key: MessageKey, params?: Record<string, string | number>) => string;

type Label = (key: string, fallback: string) => string;

/**
 * Where a card's requests go and which of its fields travel with them, as
 * sentences (M8c review). `label` gives a manifest text by key; `connection`
 * is the plugin's connection, for cards sending to its address (M8f).
 */
export function cardSends(
	card: PreviewCard,
	t: Translate,
	label: Label,
	locale: string,
	connection?: PreviewConnection
): string {
	const quote = (key: string, fallback: string) =>
		t('plugins.fieldName', { name: label(key, fallback) });
	const conn = card.connection ? connection : undefined;
	if (!card.host && !card.urlField && !conn) return t('plugins.sendsUnknown');
	const out = [
		card.host
			? t('plugins.sendsHost', { host: card.scheme ? `${card.scheme}://${card.host}` : card.host })
			: conn
				? t('plugins.sendsConnection', {
						field: quote(conn.urlField.labelKey, conn.urlField.key)
					})
				: t('plugins.sendsURL', { field: quote(card.urlField!.labelKey, card.urlField!.key) })
	];
	const sent = [...card.fields, ...(card.connectionFields ?? [])];
	if (sent.length === 0) {
		out.push(t('plugins.sendsNone'));
	} else {
		const names = sent.map((f) => quote(f.labelKey, f.key));
		out.push(
			t('plugins.sendsFields', {
				fields: new Intl.ListFormat(locale, { type: 'conjunction' }).format(names)
			})
		);
		if (card.scheme === 'http') out.push(t('plugins.plainHttp'));
	}
	return out.join(' ');
}

/**
 * Where a plugin connection's requests go and, if it takes a secret, where
 * the host puts it (M8f, Q6 = B).
 */
export function connectionSends(conn: PreviewConnection, t: Translate, label: Label): string {
	const quote = (key: string, fallback: string) =>
		t('plugins.fieldName', { name: label(key, fallback) });
	const out = [
		t('plugins.connectionTo', {
			name: quote(conn.labelKey, ''),
			field: quote(conn.urlField.labelKey, conn.urlField.key)
		})
	];
	if (conn.secret)
		out.push(
			t(conn.secret.in === 'header' ? 'plugins.secretHeader' : 'plugins.secretQuery', {
				secret: quote(conn.secret.labelKey, ''),
				name: conn.secret.name
			})
		);
	return out.join(' ');
}

/**
 * The warnings of an install or update preview about secrets already saved
 * for this plugin id and repository (#75, D's warning): `saved` is where each
 * was sent when it was typed (`{}` when unknown, saved before this was
 * recorded), `next` where the previewed version sends it. One warning per
 * saved place that differs (header names are case-insensitive, query
 * parameter names are not); an unknown place always warns. None when the
 * previewed version takes no secret: nothing saved is sent then.
 */
export function secretWarnings(
	saved: SavedPlacement[],
	next: SecretPlacement | undefined,
	t: Translate
): string[] {
	if (!next) return [];
	const place = (p: SecretPlacement) =>
		t(p.in === 'header' ? 'plugins.secretPlaceHeader' : 'plugins.secretPlaceQuery', {
			name: p.name
		});
	const out = new Set<string>();
	for (const before of saved) {
		if (!before.in || before.name === undefined) {
			out.add(t('plugins.secretUnknownPlace', { after: place(next) }));
			continue;
		}
		const same =
			before.in === next.in &&
			(before.in === 'header'
				? before.name.toLowerCase() === next.name.toLowerCase()
				: before.name === next.name);
		if (!same)
			out.add(
				t('plugins.secretMoved', {
					before: place({ in: before.in, name: before.name }),
					after: place(next)
				})
			);
	}
	return [...out];
}
