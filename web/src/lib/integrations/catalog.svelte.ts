import { getCatalog, type CardSpec, type Manifest } from '#lib/api/integrations.js';

export interface CardEntry {
	manifest: Manifest;
	spec: CardSpec;
}

/** The integration card types the server knows (GET /api/integrations). */
class CatalogState {
	manifests = $state.raw<Manifest[]>([]);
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

	/** Loads the catalog; on failure keeps what it had (cards then show as unsupported). */
	async load(fetcher: typeof fetch = fetch): Promise<void> {
		const manifests = await getCatalog(fetcher);
		if (manifests) this.manifests = manifests;
	}
}

export const catalogState = new CatalogState();
