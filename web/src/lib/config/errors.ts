import type { MessageKey } from '#lib/i18n/index.js';

/** Stable error codes sent by the server (docs/adr/0005). */
export const SERVER_CODES = [
	'required',
	'too_long',
	'out_of_range',
	'invalid_format',
	'invalid_url',
	'duplicate',
	'too_many',
	'unknown_field',
	'unknown_type',
	'unknown_connection',
	'non_ascii_host',
	'unsupported_version',
	'invalid_json',
	'invalid_config',
	'too_large'
] as const;

/** i18n key for a server error code; unknown codes get a generic message. */
export function problemKey(code: string): MessageKey {
	return (SERVER_CODES as readonly string[]).includes(code)
		? (`problem.${code}` as MessageKey)
		: 'problem.unknown';
}
