import { getCatalog, type CardSpec, type Manifest } from '#lib/api/integrations.js';
import { isHostType } from '#lib/config/hostTypes.js';
import { pluginId } from './views.js';

export interface CardEntry {
	manifest: Manifest;
	spec: CardSpec;
}

/** The integration card types the server knows (GET /api/integrations). */
class CatalogState {
	manifests = $state.raw<Manifest[]>([]);
	/** True once the catalog has loaded: only then is a type known to be missing. */
	loaded = $state(false);
	#byType = $derived(
		new Map(
			this.manifests.flatMap((m) => m.cards.map((spec) => [spec.type, { manifest: m, spec }]))
		)
	);

	/** Every integration card type, in catalog order. */
	get entries(): CardEntry[] {
		return [...this.#byType.values()];
	}

	lookup(type: string): CardEntry | undefined {
		return this.#byType.get(type);
	}

	/**
	 * Whether the board asks the server for a card's value: a known type, or
	 * once loaded a "<id>.<name>" type whose plugin is not installed (the server
	 * says why, ADR 0021).
	 */
	polls(type: string): boolean {
		return !!this.lookup(type) || (this.loaded && pluginId(type) !== null);
	}

	/** Whether a non-host card's type is known to be absent from the loaded catalog. */
	missing(type: string): boolean {
		return this.loaded && !isHostType(type) && !this.lookup(type);
	}

	/** Loads the catalog; on failure keeps what it had (cards then show as unsupported). */
	async load(fetcher: typeof fetch = fetch): Promise<void> {
		const manifests = await getCatalog(fetcher);
		if (!manifests) return;
		this.manifests = manifests;
		this.loaded = true;
	}
}

export const catalogState = new CatalogState();
