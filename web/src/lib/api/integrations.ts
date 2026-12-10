// Clients for the integration catalog and values (docs/adr/0014, 0016, 0017).
// The server is the source of truth; parsing here only drops what the UI
// could not use, so one odd entry never breaks the whole board.

export type FieldType =
	| 'text'
	| 'url'
	| 'number'
	| 'boolean'
	| 'select'
	| 'list'
	/**
	 * Value: the id of a connection of the same integration (ADR 0023), or of
	 * `Field.integration` when set (ADR 0060).
	 */
	| 'connection';

export interface Choice {
	value: string;
	labelKey: string;
}

export interface Field {
	key: string;
	type: FieldType;
	labelKey: string;
	helpKey?: string;
	required?: boolean;
	/** Text and list of text; absent = 200. */
	maxLength?: number;
	min?: number;
	max?: number;
	choices?: Choice[];
	/** List items: "text" or "url". */
	items?: 'text' | 'url';
	maxItems?: number;
	/** List of text: the form offers to fill it from a file (M7f). */
	import?: 'youtube-takeout';
	/** Text: the form searches the value by name in a built-in list (M13c). */
	search?: 'aemet-municipality';
	/** Connection field: the integration whose connections it lists (ADR 0060). */
	integration?: string;
	default?: unknown;
}

export type View =
	| 'list'
	| 'forecast'
	| 'progress'
	| 'status'
	| 'counts'
	| 'entities'
	| 'image'
	| 'gauge'
	| 'chart'
	| 'posters';

const VIEWS: readonly string[] = [
	'list',
	'forecast',
	'progress',
	'status',
	'counts',
	'entities',
	'image',
	'gauge',
	'chart',
	'posters'
] satisfies View[];

export interface CardSpec {
	type: string;
	labelKey: string;
	fields: Field[];
	view: View;
	/** Whether the card may use the `stat` variant. */
	stat: boolean;
	/**
	 * Whether `list` items may carry an https image loaded from another site
	 * (ADR 0067); only some built-in card types (news).
	 */
	remoteImages?: boolean;
	/** Only signed-in users see cards of this type (ADR 0065). */
	private?: boolean;
	ttlSec: number;
	w: number;
	h: number;
}

export interface SecretSpec {
	labelKey: string;
	helpKey?: string;
	/**
	 * Where the server puts the secret: never sent back to this UI. `session` and
	 * `basic` are a password the host signs in with (ADR 0062); the login itself
	 * is not part of what the UI needs.
	 */
	in: 'header' | 'query' | 'session' | 'basic' | 'subsonic' | 'wslogin' | 'address';
	/** The header or query name; empty for a password or an address. */
	name: string;
	/** The key of the connection's text field holding the user name. */
	userField?: string;
	prefix?: string;
	/** Goes after the value, header only. */
	suffix?: string;
	/** The connection also works without a secret (ADR 0045). */
	optional?: boolean;
}

/** The connection an integration's cards share (ADR 0023). */
export interface ConnectionSpec {
	labelKey: string;
	/** Its non-secret options, edited with the card form controls. */
	fields: Field[];
	/** The key of the url field whose origin is the connection's address. */
	urlField?: string;
	/** A fixed address, "https://host[:port]", when there is no url field. */
	origin?: string;
	/** Whether a connection may skip certificate checks. */
	insecureTls: boolean;
	secret?: SecretSpec;
	testable: boolean;
	/** Set by the host: the connection has the "Allow actions" switch (ADR 0073). */
	actionSwitch: boolean;
}

export interface Manifest {
	id: string;
	version: string;
	contract: number;
	cards: CardSpec[];
	/** Texts by locale, then key. */
	i18n: Record<string, Record<string, string>>;
	connection?: ConnectionSpec;
	/** Built-ins only (ADR 0070): groups the card picker. */
	category?: string;
}

/** The contract version this UI understands (ADR 0014). */
export const CONTRACT_VERSION = 1;

const FIELD_TYPES: readonly string[] = [
	'text',
	'url',
	'number',
	'boolean',
	'select',
	'list',
	'connection'
];

function isObject(v: unknown): v is Record<string, unknown> {
	return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function isString(v: unknown): v is string {
	return typeof v === 'string';
}

function parseField(v: unknown): Field | null {
	if (!isObject(v) || !isString(v.key) || !isString(v.labelKey)) return null;
	if (!isString(v.type) || !FIELD_TYPES.includes(v.type)) return null;
	const f = v as unknown as Field;
	if (f.type === 'select') {
		if (!Array.isArray(f.choices)) return null;
		if (!f.choices.every((c) => isObject(c) && isString(c.value) && isString(c.labelKey)))
			return null;
	}
	if (f.type === 'list' && f.items !== 'text' && f.items !== 'url') return null;
	return f;
}

const SECRET_PLACES: readonly string[] = [
	'header',
	'query',
	'session',
	'basic',
	'subsonic',
	'wslogin',
	'address'
];

function parseSecret(v: unknown): SecretSpec | null {
	if (!isObject(v) || !isString(v.labelKey)) return null;
	if (!SECRET_PLACES.includes(v.in as string)) return null;
	const nameless =
		v.in === 'session' ||
		v.in === 'basic' ||
		v.in === 'subsonic' ||
		v.in === 'wslogin' ||
		v.in === 'address';
	// A header or query secret has a name; a password or an address has none.
	if (!nameless && !isString(v.name)) return null;
	const s: SecretSpec = {
		labelKey: v.labelKey,
		in: v.in as SecretSpec['in'],
		name: isString(v.name) ? v.name : ''
	};
	if (isString(v.userField) && v.userField !== '') s.userField = v.userField;
	if (isString(v.helpKey)) s.helpKey = v.helpKey;
	if (isString(v.prefix)) s.prefix = v.prefix;
	if (isString(v.suffix)) s.suffix = v.suffix;
	if (v.optional === true) s.optional = true;
	return s;
}

function parseConnection(v: unknown): ConnectionSpec | null {
	if (!isObject(v) || !isString(v.labelKey) || !Array.isArray(v.fields)) return null;
	const fields = v.fields.map(parseField);
	if (fields.some((f) => f === null || f.type === 'connection')) return null;
	const c: ConnectionSpec = {
		labelKey: v.labelKey,
		fields: fields as Field[],
		insecureTls: v.insecureTls === true,
		testable: v.testable === true,
		actionSwitch: v.actionSwitch === true
	};
	if (isString(v.urlField)) c.urlField = v.urlField;
	if (isString(v.origin)) c.origin = v.origin;
	if (v.secret !== undefined) {
		const s = parseSecret(v.secret);
		if (!s) return null;
		c.secret = s;
	}
	return c;
}

function parseCard(v: unknown): CardSpec | null {
	if (!isObject(v) || !isString(v.type) || !isString(v.labelKey)) return null;
	if (!isString(v.view) || !VIEWS.includes(v.view)) return null;
	if (!Array.isArray(v.fields)) return null;
	const fields = v.fields.map(parseField);
	if (fields.some((f) => f === null)) return null;
	const num = (n: unknown, d: number) => (typeof n === 'number' && n > 0 ? n : d);
	return {
		type: v.type,
		labelKey: v.labelKey,
		fields: fields as Field[],
		view: v.view as View,
		stat: v.stat === true,
		...(v.remoteImages === true ? { remoteImages: true } : {}),
		...(v.private === true ? { private: true } : {}),
		ttlSec: num(v.ttlSec, 600),
		w: num(v.w, 1),
		h: num(v.h, 1)
	};
}

function parseManifest(v: unknown): Manifest | null {
	if (!isObject(v) || !isString(v.id) || v.contract !== CONTRACT_VERSION) return null;
	if (!Array.isArray(v.cards)) return null;
	const connection = v.connection === undefined ? null : parseConnection(v.connection);
	// A card with a connection field needs the spec to edit that connection.
	const cards = v.cards
		.map(parseCard)
		.filter((c): c is CardSpec => c !== null)
		// A field naming an integration (ADR 0060) uses that integration's connections.
		.filter((c) => connection || !c.fields.some((f) => f.type === 'connection' && !f.integration));
	const i18n: Manifest['i18n'] = {};
	if (isObject(v.i18n)) {
		for (const [loc, texts] of Object.entries(v.i18n)) {
			if (!isObject(texts)) continue;
			i18n[loc] = Object.fromEntries(
				Object.entries(texts).filter(([, s]) => isString(s))
			) as Record<string, string>;
		}
	}
	const m: Manifest = {
		id: v.id,
		version: isString(v.version) ? v.version : '',
		contract: v.contract,
		cards,
		i18n
	};
	if (connection) m.connection = connection;
	if (isString(v.category) && v.category !== '') m.category = v.category;
	return m;
}

/** GET /api/integrations: the known card types; null on any failure. Never throws. */
export async function getCatalog(fetcher: typeof fetch = fetch): Promise<Manifest[] | null> {
	try {
		const res = await fetcher('/api/integrations', { cache: 'no-store' });
		if (!res.ok) return null;
		const body: unknown = await res.json();
		if (!isObject(body) || !Array.isArray(body.integrations)) return null;
		return body.integrations.map(parseManifest).filter((m): m is Manifest => m !== null);
	} catch {
		return null;
	}
}

export interface Stat {
	value: string;
	unit?: string;
	label?: string;
	/** Space-separated manifest text keys; the UI translates and joins them. */
	labelKeys?: string;
	condition?: string;
}

export interface FetchError {
	code: string;
	status?: number;
	/** The missing permission of a missing_permission error (ADR 0066). */
	permission?: string;
	at: string;
}

/**
 * The host action vocabulary (ADR 0043 Decision 1), mirrored from Go
 * (internal/integration/action.go): the only action names sent to the server.
 */
export const ACTION_NAMES = [
	'toggle',
	'turn_on',
	'turn_off',
	'activate',
	'run',
	'press',
	'start',
	'stop',
	'restart',
	'pause',
	'resume',
	'pauseAll',
	'resumeAll',
	'pause5m',
	'pause30m',
	'pauseIndef',
	'resumeBlocking',
	'approve',
	'decline'
] as const;

export type ActionName = (typeof ACTION_NAMES)[number];

/** Target id → the actions this user may take on it (ADR 0043 Decision 4). */
export type CardActions = Record<string, ActionName[]>;

const MAX_ACTION_TARGET = 255;

export function isAction(v: unknown): v is ActionName {
	return typeof v === 'string' && (ACTION_NAMES as readonly string[]).includes(v);
}

/**
 * The `actions` of a values entry: known action names only, targets of 1–255
 * characters with at least one; undefined when nothing is left.
 */
export function parseActions(v: unknown): CardActions | undefined {
	if (!isObject(v)) return undefined;
	const out: CardActions = {};
	let any = false;
	for (const [target, list] of Object.entries(v)) {
		if (target.length === 0 || target.length > MAX_ACTION_TARGET || !Array.isArray(list)) continue;
		const names = [...new Set(list.filter(isAction))];
		if (names.length === 0) continue;
		// defineProperty: a target named "__proto__" stays an own key.
		Object.defineProperty(out, target, { value: names, enumerable: true, writable: true });
		any = true;
	}
	return any ? out : undefined;
}

/** One card's latest value, as served by GET /api/values (ADR 0016). */
export interface ValueResult {
	value: { stat?: Stat; data: unknown } | null;
	fetchedAt: string | null;
	stale: boolean;
	error: FetchError | null;
	/** What the caller may do on the card; absent for guests (ADR 0043). */
	actions?: CardActions;
}

export type ValueMap = Record<string, ValueResult>;

function parseStat(v: unknown): Stat | undefined {
	if (!isObject(v) || !isString(v.value)) return undefined;
	const s: Stat = { value: v.value };
	if (isString(v.unit)) s.unit = v.unit;
	if (isString(v.label)) s.label = v.label;
	if (isString(v.labelKeys)) s.labelKeys = v.labelKeys;
	if (isString(v.condition)) s.condition = v.condition;
	return s;
}

/** One entry of GET /api/values (or an action's result); null if unusable. */
export function parseResult(v: unknown): ValueResult | null {
	if (!isObject(v)) return null;
	let value: ValueResult['value'] = null;
	if (isObject(v.value)) {
		value = { data: v.value.data };
		const stat = parseStat(v.value.stat);
		if (stat) value.stat = stat;
	}
	let error: FetchError | null = null;
	if (isObject(v.error) && isString(v.error.code)) {
		error = { code: v.error.code, at: isString(v.error.at) ? v.error.at : '' };
		if (typeof v.error.status === 'number') error.status = v.error.status;
		if (isString(v.error.permission)) error.permission = v.error.permission;
	}
	if (!value && !error) return null;
	const r: ValueResult = {
		value,
		fetchedAt: isString(v.fetchedAt) ? v.fetchedAt : null,
		stale: v.stale === true,
		error
	};
	const actions = parseActions(v.actions);
	if (actions) r.actions = actions;
	return r;
}

/** GET /api/values for the given card ids (ids only); null on any failure. Never throws. */
export async function getValues(
	ids: string[],
	fetcher: typeof fetch = fetch
): Promise<ValueMap | null> {
	if (ids.length === 0) return {};
	try {
		const res = await fetcher(`/api/values?cards=${ids.map(encodeURIComponent).join(',')}`, {
			cache: 'no-store'
		});
		if (!res.ok) return null;
		const body: unknown = await res.json();
		if (!isObject(body)) return null;
		// fromEntries makes every id an own property, "__proto__" included.
		return Object.fromEntries(
			Object.entries(body).flatMap(([id, raw]): [string, ValueResult][] => {
				const r = parseResult(raw);
				return r ? [[id, r]] : [];
			})
		);
	} catch {
		return null;
	}
}
