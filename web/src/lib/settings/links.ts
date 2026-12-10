import { goto } from '$app/navigation';
import { resolve } from '$app/paths';

/**
 * The settings page's Connections section with that connection's form open.
 * The page matches `open` against the draft's connections; an unknown id opens
 * nothing.
 */
export function connectionHref(id: string): string {
	return `${resolve('/settings/[section]', { section: 'connections' })}?open=${encodeURIComponent(id)}`;
}

/** Goes to that connection's form on the settings page (the edit draft is kept). */
export function openConnection(id: string): void {
	// eslint-disable-next-line svelte/no-navigation-without-resolve -- connectionHref is built with resolve()
	void goto(connectionHref(id));
}
