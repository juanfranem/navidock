<script lang="ts">
	import type { LinkOptions } from '#lib/config/types.js';
	import LinkIcon from './LinkIcon.svelte';

	/** Icon + label of a link card; shared by the view and edit mode. */
	let { options }: { options: LinkOptions } = $props();
</script>

<LinkIcon icon={options.icon} label={options.label} />
<span class="label">{options.label}</span>

<style>
	.label {
		font-size: var(--text-md);
		font-weight: var(--weight-title);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	/* Narrow cells: smaller label (the card stacks icon and label). */
	@container (max-width: 8rem) {
		.label {
			max-width: 100%;
			font-size: var(--text-xs);
		}
	}
</style>
