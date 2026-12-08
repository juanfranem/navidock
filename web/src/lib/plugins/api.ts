// Client for /api/plugins… (M8d, ADR 0021). Every route needs a signed-in
// user (Q3 = B). Manifest texts in the answers are plain text: callers render
// them as text, never as HTML (Q2 = A).

export interface Problem {
	path: string;
	code: string;
}

export interface InstalledPlugin {
	id: string;
	/** Canonical github.com/<owner>/<repo>. */
	source: string;
	version: string;
	previousVersion?: string;
	installedAt: string;
	nameKey?: string;
	/** Why it is not serving cards (load code, or not_loaded). */
	error?: string;
	/** The installed version's permissions.hosts. */
	hosts: string[];
}

/** Where the host puts a connection's secret: a header or a query parameter. */
export interface SecretPlacement {
	in: 'header' | 'query';
	name: string;
}

/** Where a saved secret was sent when it was typed; empty when unknown (#75). */
export type SavedPlacement = Partial<SecretPlacement>;

/** Texts by locale, then key. */
export type Texts = Record<string, Record<string, string>>;

export interface PluginList {
	plugins: InstalledPlugin[];
	/** Name texts by plugin id. */
	i18n: Record<string, Texts>;
}

export interface Candidate {
	version: string;
	publishedAt?: string;
	/** Why this version cannot be installed (e.g. host_too_old). */
	error?: string;
}

export interface PreviewField {
	key: string;
	labelKey: string;
}

export interface PreviewCard {
	type: string;
	labelKey: string;
	/** A fixed host the card's request goes to… */
	host?: string;
	/** The fixed host's scheme: "http" or "https". */
	scheme?: string;
	/** …or the url field whose address it goes to… */
	urlField?: PreviewField;
	/** …or the address of the plugin's connection (M8f). */
	connection?: boolean;
	/** The other fields sent with it. */
	fields: PreviewField[];
	/** The connection's fields sent with it. */
	connectionFields?: PreviewField[];
}

/** Where a plugin connection's requests and secret go (M8f, Q6 = B). */
export interface PreviewConnection {
	labelKey: string;
	/** The url field whose address the user types. */
	urlField: PreviewField;
	/** Where the host puts the secret, if the connection takes one. */
	secret?: { labelKey: string; in: 'header' | 'query'; name: string };
}

export interface PluginPreview {
	id: string;
	version: string;
	publishedAt?: string;
	sha256: string;
	nameKey: string;
	descriptionKey: string;
	hosts: string[];
	/** Risky hosts: loopback, private or wide_wildcard. */
	hostRisks: Record<string, string>;
	cards: PreviewCard[];
	connection?: PreviewConnection;
	/**
	 * Where the secrets saved for this plugin id and repository were sent
	 * when they were typed (#75); unknown places are `{}`.
	 */
	savedSecrets: SavedPlacement[];
	i18n: Texts;
}

export interface Preview {
	source: string;
	versions: Candidate[];
	plugin: PluginPreview;
}

export interface UpdateCheck {
	id: string;
	version: string;
	versions: Candidate[];
}

export type PluginError =
	| { kind: 'network' }
	| {
			kind: 'api';
			status: number;
			/** The server's error code; '' when the body had none. */
			code: string;
			problems: Problem[];
			versions: Candidate[];
			resetAt?: string;
	  };

export type PluginResult<T> = { ok: true; value: T } | { ok: false; error: PluginError };

type Obj = Record<string, unknown>;

const isObject = (v: unknown): v is Obj => typeof v === 'object' && v !== null && !Array.isArray(v);
const str = (v: unknown): v is string => typeof v === 'string';
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter(str) : []);

function texts(v: unknown): Texts {
	const out: Texts = {};
	if (!isObject(v)) return out;
	for (const [loc, t] of Object.entries(v)) {
		if (!isObject(t)) continue;
		out[loc] = Object.fromEntries(Object.entries(t).filter(([, s]) => str(s))) as Record<
			string,
			string
		>;
	}
	return out;
}

function stringMap(v: unknown): Record<string, string> {
	return isObject(v)
		? (Object.fromEntries(Object.entries(v).filter(([, s]) => str(s))) as Record<string, string>)
		: {};
}

function candidates(v: unknown): Candidate[] {
	if (!Array.isArray(v)) return [];
	return v.flatMap((c): Candidate[] => {
		if (!isObject(c) || !str(c.version)) return [];
		const out: Candidate = { version: c.version };
		if (str(c.publishedAt)) out.publishedAt = c.publishedAt;
		if (str(c.error)) out.error = c.error;
		return [out];
	});
}

function field(v: unknown): PreviewField | null {
	return isObject(v) && str(v.key) && str(v.labelKey) ? { key: v.key, labelKey: v.labelKey } : null;
}

function card(v: unknown): PreviewCard | null {
	if (!isObject(v) || !str(v.type) || !str(v.labelKey)) return null;
	const out: PreviewCard = {
		type: v.type,
		labelKey: v.labelKey,
		fields: Array.isArray(v.fields)
			? v.fields.map(field).filter((f): f is PreviewField => f !== null)
			: []
	};
	if (str(v.host)) out.host = v.host;
	if (str(v.scheme)) out.scheme = v.scheme;
	const url = field(v.urlField);
	if (url) out.urlField = url;
	if (v.connection === true) out.connection = true;
	if (Array.isArray(v.connectionFields))
		out.connectionFields = v.connectionFields
			.map(field)
			.filter((f): f is PreviewField => f !== null);
	return out;
}

function connection(v: unknown): PreviewConnection | null {
	if (!isObject(v) || !str(v.labelKey)) return null;
	const url = field(v.urlField);
	if (!url) return null;
	const out: PreviewConnection = { labelKey: v.labelKey, urlField: url };
	const s = v.secret;
	if (isObject(s) && str(s.labelKey) && str(s.name) && (s.in === 'header' || s.in === 'query'))
		out.secret = { labelKey: s.labelKey, in: s.in, name: s.name };
	return out;
}

/** A saved secret's place; anything odd is unknown, so it still warns. */
function savedPlacement(v: unknown): SavedPlacement {
	return isObject(v) && str(v.name) && (v.in === 'header' || v.in === 'query')
		? { in: v.in, name: v.name }
		: {};
}

function installed(v: unknown): InstalledPlugin | null {
	if (!isObject(v) || !str(v.id) || !str(v.source) || !str(v.version)) return null;
	const out: InstalledPlugin = {
		id: v.id,
		source: v.source,
		version: v.version,
		installedAt: str(v.installedAt) ? v.installedAt : '',
		hosts: strings(v.hosts)
	};
	if (str(v.previousVersion)) out.previousVersion = v.previousVersion;
	if (str(v.nameKey)) out.nameKey = v.nameKey;
	if (str(v.error)) out.error = v.error;
	return out;
}

function parseList(b: Obj): PluginList | null {
	if (!Array.isArray(b.plugins)) return null;
	const i18n: PluginList['i18n'] = {};
	if (isObject(b.i18n)) for (const [id, t] of Object.entries(b.i18n)) i18n[id] = texts(t);
	return {
		plugins: b.plugins.map(installed).filter((p): p is InstalledPlugin => p !== null),
		i18n
	};
}

function parsePreview(b: Obj): Preview | null {
	const p = b.plugin;
	if (!str(b.source) || !isObject(p) || !str(p.id) || !str(p.version) || !str(p.sha256))
		return null;
	const plugin: PluginPreview = {
		id: p.id,
		version: p.version,
		sha256: p.sha256,
		nameKey: str(p.nameKey) ? p.nameKey : '',
		descriptionKey: str(p.descriptionKey) ? p.descriptionKey : '',
		hosts: strings(p.hosts),
		hostRisks: stringMap(p.hostRisks),
		cards: Array.isArray(p.cards)
			? p.cards.map(card).filter((c): c is PreviewCard => c !== null)
			: [],
		savedSecrets: Array.isArray(p.savedSecrets) ? p.savedSecrets.map(savedPlacement) : [],
		i18n: texts(p.i18n)
	};
	if (str(p.publishedAt)) plugin.publishedAt = p.publishedAt;
	const conn = connection(p.connection);
	if (conn) plugin.connection = conn;
	return { source: b.source, versions: candidates(b.versions), plugin };
}

function parseCheck(b: Obj): UpdateCheck | null {
	if (!str(b.id) || !str(b.version)) return null;
	return { id: b.id, version: b.version, versions: candidates(b.versions) };
}

async function readJSON(res: Response): Promise<Obj | null> {
	try {
		const b: unknown = await res.json();
		return isObject(b) ? b : null;
	} catch {
		return null;
	}
}

async function toError(res: Response): Promise<PluginError> {
	const b = (await readJSON(res)) ?? {};
	const error: PluginError = {
		kind: 'api',
		status: res.status,
		code: str(b.error) ? b.error : '',
		problems: Array.isArray(b.problems)
			? b.problems.flatMap((p): Problem[] =>
					isObject(p) && str(p.code) ? [{ path: str(p.path) ? p.path : '', code: p.code }] : []
				)
			: [],
		versions: candidates(b.versions)
	};
	if (str(b.resetAt)) error.resetAt = b.resetAt;
	return error;
}

async function call<T>(
	fetcher: typeof fetch,
	path: string,
	method: string,
	body: unknown,
	parse: ((b: Obj) => T | null) | null
): Promise<PluginResult<T>> {
	let res: Response;
	try {
		res = await fetcher(path, {
			method,
			cache: 'no-store',
			...(body === undefined
				? {}
				: { body: JSON.stringify(body), headers: { 'Content-Type': 'application/json' } })
		});
	} catch {
		return { ok: false, error: { kind: 'network' } };
	}
	if (!res.ok) return { ok: false, error: await toError(res) };
	if (!parse) return { ok: true, value: undefined as T };
	const b = await readJSON(res);
	const value = b && parse(b);
	return value
		? { ok: true, value }
		: {
				ok: false,
				error: { kind: 'api', status: res.status, code: '', problems: [], versions: [] }
			};
}

const pluginPath = (id: string) => `/api/plugins/${encodeURIComponent(id)}`;

/** GET /api/plugins. */
export function listPlugins(fetcher: typeof fetch = fetch) {
	return call(fetcher, '/api/plugins', 'GET', undefined, parseList);
}

/** POST /api/plugins/preview: the newest compatible version, or `version`. */
export function previewPlugin(source: string, version?: string, fetcher: typeof fetch = fetch) {
	return call(
		fetcher,
		'/api/plugins/preview',
		'POST',
		version ? { source, version } : { source },
		parsePreview
	);
}

/** POST /api/plugins: installs exactly the previewed digest (Q4 = A). */
export function installPlugin(
	source: string,
	version: string,
	sha256: string,
	fetcher: typeof fetch = fetch
) {
	return call(fetcher, '/api/plugins', 'POST', { source, version, sha256 }, parseList);
}

/** POST /api/plugins/{id}/check: newer versions, nothing changes. */
export function checkUpdates(id: string, fetcher: typeof fetch = fetch) {
	return call(fetcher, `${pluginPath(id)}/check`, 'POST', undefined, parseCheck);
}

/** POST /api/plugins/{id}/update with the previewed digest. */
export function updatePlugin(
	id: string,
	version: string,
	sha256: string,
	fetcher: typeof fetch = fetch
) {
	return call(fetcher, `${pluginPath(id)}/update`, 'POST', { version, sha256 }, parseList);
}

/** POST /api/plugins/{id}/rollback: back to the previous version. */
export function rollbackPlugin(id: string, fetcher: typeof fetch = fetch) {
	return call(fetcher, `${pluginPath(id)}/rollback`, 'POST', undefined, parseList);
}

/** DELETE /api/plugins/{id}: its cards stay, as "not installed". */
export function removePlugin(id: string, fetcher: typeof fetch = fetch) {
	return call<void>(fetcher, pluginPath(id), 'DELETE', undefined, null);
}
