// The `entities` view (ADR 0031): rows of named things with a state, such as
// Home Assistant entities. The server already checked and cleaned the value
// (integration.CheckValue); this reader applies the same rules on the shared
// cases in internal/integration/testdata/entities-cases.json so the UI never
// shows a shape it does not expect, and ignores keys it does not know.
import type { Stat } from '#lib/api/integrations.js';
import type { MessageKey } from '#lib/i18n/index.js';

/** Row statuses, kinds, state words and icons, as the Go side lists them. */
export const STATUSES = ['ok', 'unavailable', 'not_found'] as const;
export const KINDS = ['sensor', 'binary', 'toggle'] as const;
export const STATE_KEYS = [
	'on',
	'off',
	'open',
	'closed',
	'opening',
	'closing',
	'detected',
	'clear',
	'wet',
	'dry',
	'connected',
	'disconnected',
	'low',
	'normal',
	'problem',
	'ok',
	'locked',
	'unlocked',
	'jammed',
	'home',
	'away',
	'unknown'
] as const;
export const ICONS = [
	'generic',
	'temperature',
	'humidity',
	'power',
	'battery',
	'door',
	'window',
	'motion',
	'light',
	'switch',
	'lock',
	'person',
	'fan',
	'cover',
	'thermostat',
	'camera'
] as const;
/** What a thermostat is doing (ADR 0068). */
export const ACTIVITIES = [
	'heating',
	'cooling',
	'idle',
	'drying',
	'fan',
	'preheating',
	'defrosting',
	'off'
] as const;

export type EntityStatus = (typeof STATUSES)[number];
export type EntityKind = (typeof KINDS)[number];
export type StateKey = (typeof STATE_KEYS)[number];
export type EntityIcon = (typeof ICONS)[number];
export type Activity = (typeof ACTIVITIES)[number];

export interface Entity {
	id: string;
	name: string;
	status: EntityStatus;
	kind: EntityKind;
	on?: boolean;
	state?: string;
	stateKey?: StateKey;
	unit?: string;
	icon: EntityIcon;
	changedAt?: string;
	target?: number;
	activity?: Activity;
	position?: number;
}

export interface Entities {
	items: Entity[];
}

const MAX_ITEMS = 50;

const isObject = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);
const oneOf = <T extends string>(list: readonly T[], v: unknown): v is T =>
	(list as readonly unknown[]).includes(v);
/** Trimmed and cut to max characters, or "" when not a string. */
const text = (v: unknown, max: number): string =>
	typeof v === 'string' ? [...v.trim()].slice(0, max).join('').trim() : '';

function utc(v: unknown): string | undefined {
	if (typeof v !== 'string') return undefined;
	const m = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/i.exec(v);
	const ms = m ? Date.parse(v) : NaN;
	return Number.isNaN(ms) ? undefined : new Date(ms).toISOString().replace(/\.\d{3}Z$/, 'Z');
}

function row(v: unknown): Entity | null {
	if (!isObject(v)) return null;
	const id = text(v.id, 255);
	const name = text(v.name, 100);
	if (!id || !name || !oneOf(STATUSES, v.status) || !oneOf(KINDS, v.kind)) return null;
	// null is no value, as in Go.
	if (v.on !== undefined && v.on !== null && typeof v.on !== 'boolean') return null;
	const e: Entity = {
		id,
		name,
		status: v.status,
		kind: v.kind,
		icon: oneOf(ICONS, v.icon) ? v.icon : 'generic'
	};
	if (v.status === 'ok') {
		if (typeof v.on === 'boolean' && v.kind !== 'sensor') e.on = v.on;
		const state = text(v.state, 64);
		if (state) e.state = state;
		if (oneOf(STATE_KEYS, v.stateKey)) e.stateKey = v.stateKey;
		const unit = text(v.unit, 16);
		if (unit) e.unit = unit;
		if (typeof v.target === 'number' && Number.isFinite(v.target) && Math.abs(v.target) <= 1e15)
			e.target = v.target;
		if (oneOf(ACTIVITIES, v.activity)) e.activity = v.activity;
		if (
			typeof v.position === 'number' &&
			Number.isInteger(v.position) &&
			v.position >= 0 &&
			v.position <= 100
		)
			e.position = v.position;
	}
	const changedAt = utc(v.changedAt);
	if (changedAt) e.changedAt = changedAt;
	return e;
}

/** `entities` data, or null when it is not one (a bad row spoils the value, as on the server). */
export function readEntities(data: unknown): Entities | null {
	if (!isObject(data) || !Array.isArray(data.items) || data.items.length === 0) return null;
	const items: Entity[] = [];
	for (const raw of data.items.slice(0, MAX_ITEMS)) {
		const e = row(raw);
		if (!e) return null;
		items.push(e);
	}
	return { items };
}

const NUMBER = /^-?\d+(\.\d+)?(e[+-]?\d+)?$/i;

/** A numeric state in the locale with at most 2 decimals; any other text as is. */
export function formatState(state: string, locale: string): string {
	const s = state.trim();
	const n = NUMBER.test(s) ? Number(s) : NaN;
	if (!Number.isFinite(n)) return s;
	return new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(n);
}

/** The target temperature in the locale with the row's unit, e.g. "22 °C". */
export function formatTarget(e: Entity, locale: string): string {
	if (e.target === undefined) return '';
	const n = new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(e.target);
	return e.unit ? `${n} ${e.unit}` : n;
}

/** A cover's opening in the locale, e.g. "40%". */
export function formatPosition(e: Entity, locale: string): string {
	if (e.position === undefined) return '';
	return new Intl.NumberFormat(locale, { style: 'percent' }).format(e.position / 100);
}

type Translate = (key: MessageKey) => string;

export const stateText = (k: StateKey, t: Translate): string => t(`entities.state.${k}`);

/** What a row shows on its right: the translated word, the formatted state and unit, or why not. */
export function entityValue(e: Entity, locale: string, t: Translate): string {
	if (e.status === 'unavailable') return t('entities.unavailable');
	if (e.status === 'not_found') return t('entities.notFound');
	if (e.stateKey) return stateText(e.stateKey, t);
	if (e.state)
		return e.unit ? `${formatState(e.state, locale)} ${e.unit}` : formatState(e.state, locale);
	return '—';
}

/**
 * What the `stat` variant and list sections show (ADR 0031): the card's
 * stat with its number in the locale or, without one, the first row.
 */
export function entityStat(
	entities: Entities,
	stat: Stat | undefined,
	locale: string,
	t: Translate
): Stat {
	if (stat) return { ...stat, value: formatState(stat.value, locale) };
	const first = entities.items[0];
	return { value: entityValue(first, locale, t), label: first.name };
}
