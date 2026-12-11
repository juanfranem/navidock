import type { ConnectionError } from '#lib/api/connections.js';
import { problemKey } from '#lib/config/errors.js';
import type { MessageKey } from '#lib/i18n/index.js';
import type { Editor } from './editor.svelte.js';

type Translate = (key: MessageKey, params?: Record<string, string | number>) => string;

/** Why a connection's key was not saved, translated. */
function secretReason(tr: Translate, e: ConnectionError): string {
	switch (e.kind) {
		case 'unauthenticated':
			return tr('errors.unauthenticated');
		case 'unknown_connection':
			return tr('problem.unknown_connection');
		case 'invalid':
			return tr(problemKey(e.details[0]?.code ?? e.code));
		default:
			return tr('edit.saveFailed', { status: e.status });
	}
}

/** The sentence for a save that stored the dashboard but not a connection's key (shown inline and as a toast). */
export function secretFailedText(
	tr: Translate,
	editor: Editor,
	f: { connection: string; error: ConnectionError }
): string {
	return tr('connections.secretFailed', {
		name: editor.draft.connections?.find((c) => c.id === f.connection)?.name ?? f.connection,
		reason: secretReason(tr, f.error)
	});
}
