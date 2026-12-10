import type { ConnectionSpec, Manifest } from '#lib/api/integrations.js';
import type { Connection } from '#lib/config/types.js';
import { keyWarning, type KeyState } from './connections.js';
import { GROUP_ORDER, type GroupId } from './pickerGroups.js';

/** A service that can have connections, with the ones the draft has. */
export interface ServiceEntry {
	manifest: Manifest;
	connections: Connection[];
}

export interface ServiceGroup {
	category: GroupId;
	services: ServiceEntry[];
}

function groupOf(m: Manifest): GroupId {
	return GROUP_ORDER.find((g) => g === m.category && g !== 'other') ?? 'other';
}

/**
 * The services that can have a connection by category (docs order, plugins
 * under "other"), each with its connections (M22g). `query` keeps the
 * services whose name (`label`) or id, or one of whose connections' names,
 * contains it, ignoring case and surrounding spaces.
 */
export function serviceGroups(
	manifests: readonly Manifest[],
	connections: readonly Connection[],
	query: string,
	label: (m: Manifest) => string
): ServiceGroup[] {
	const q = query.trim().toLowerCase();
	const groups = GROUP_ORDER.map((category): ServiceGroup => ({ category, services: [] }));
	for (const m of manifests) {
		if (!m.connection) continue;
		const own = connections.filter((c) => c.integration === m.id);
		const hit =
			q === '' ||
			[label(m), m.id, ...own.map((c) => c.name)].some((s) => s.toLowerCase().includes(q));
		if (hit)
			groups[GROUP_ORDER.indexOf(groupOf(m))].services.push({ manifest: m, connections: own });
	}
	return groups.filter((g) => g.services.length > 0);
}

/**
 * The connections whose integration is not in the catalog (or has no
 * connection spec), for instance after a plugin was removed (ADR 0023 keeps
 * them). `query` keeps those whose name or integration id contains it.
 */
export function orphanConnections(
	manifests: readonly Manifest[],
	connections: readonly Connection[],
	query: string
): Connection[] {
	const q = query.trim().toLowerCase();
	return connections.filter(
		(c) =>
			!manifests.some((m) => m.id === c.integration && m.connection) &&
			(q === '' || [c.name, c.integration].some((s) => s.toLowerCase().includes(q)))
	);
}

/** connected, needs attention, or no connection at all. */
export type ServiceStatus = 'connected' | 'attention' | 'none';

/**
 * A service's status from the key states of its connections: attention when
 * a key is missing (and needed), for another address, unreadable or waiting
 * to be removed; this is the key, not whether the service answers.
 */
export function serviceStatus(spec: ConnectionSpec, states: readonly KeyState[]): ServiceStatus {
	if (states.length === 0) return 'none';
	const bad = states.some((s) => keyWarning(spec, s) || s === 'removing' || s === 'unknown');
	return bad ? 'attention' : 'connected';
}
