// Client for card actions (ADR 0043): POST /api/cards/{cardId}/action with a
// target the card offers and a host action name. The server decides what
// runs upstream; this only reports what happened.
import { parseResult, type ActionName, type ValueResult } from './integrations.js';

/** What an action did. */
export type ActionOutcome =
	/** The upstream accepted it; result is the card's new value when it was ready. */
	| { ok: true; result?: ValueResult }
	/**
	 * Refused or failed: a 4xx code from NaviDock (rate_limited,
	 * action_not_allowed, login_required, unauthenticated…) or an upstream
	 * error code of ADR 0017 with its HTTP status.
	 */
	| { ok: false; code: string; status?: number };

function isObject(v: unknown): v is Record<string, unknown> {
	return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/**
 * The explicit action a switch sends for the state it shows (ADR 0043
 * Decision 5): turn_off when on, turn_on when off, toggle when unknown, so a
 * double click or a stale view never flips twice.
 */
export function switchAction(on: boolean | undefined): ActionName {
	if (on === true) return 'turn_off';
	if (on === false) return 'turn_on';
	return 'toggle';
}

/** POST /api/cards/{cardId}/action. Never throws. */
export async function postCardAction(
	cardId: string,
	target: string,
	action: ActionName,
	fetcher: typeof fetch = fetch
): Promise<ActionOutcome> {
	let res: Response;
	try {
		res = await fetcher(`/api/cards/${encodeURIComponent(cardId)}/action`, {
			method: 'POST',
			cache: 'no-store',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ target, action })
		});
	} catch {
		return { ok: false, code: 'unknown' };
	}
	let body: unknown = null;
	try {
		body = await res.json();
	} catch {
		// not JSON: the status decides
	}
	if (!res.ok) {
		if (res.status === 401) return { ok: false, code: 'unauthenticated' };
		const code = isObject(body) && typeof body.error === 'string' ? body.error : 'unknown';
		return { ok: false, code };
	}
	if (isObject(body) && body.ok === true) {
		const result = body.result === undefined ? null : parseResult(body.result);
		return result ? { ok: true, result } : { ok: true };
	}
	if (isObject(body) && body.ok === false && isObject(body.error)) {
		const e = body.error;
		if (typeof e.code === 'string') {
			const out: ActionOutcome = { ok: false, code: e.code };
			if (typeof e.status === 'number') out.status = e.status;
			return out;
		}
	}
	return { ok: false, code: 'unknown' };
}

/**
 * The action names that ask first (ADR 0073 Decision 5): a guard against a
 * mis-click, not a security control. One list for every view; "decline" joins
 * it when M17d adds it.
 */
/** The actions that have an `actions.confirm.<action>` text. */
export type ConfirmAction = 'stop' | 'restart';
/** One pending confirmation: the row's target, the action and the row's name. */
export interface ConfirmRequest {
	target: string;
	action: ConfirmAction;
	name: string;
}
const CONFIRM_ACTIONS: readonly ConfirmAction[] = ['stop', 'restart'];

/** Whether the UI asks the user before sending action. */
export function needsConfirm(action: ActionName): action is ConfirmAction {
	return (CONFIRM_ACTIONS as readonly string[]).includes(action);
}
