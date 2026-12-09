<script lang="ts">
	import type { EntityIcon } from '#lib/integrations/entities.js';

	/**
	 * An `entities` row icon (ADR 0031), drawn inline; decorative, the row
	 * names the entity. `open` draws the open form of doors, covers and locks.
	 */
	let {
		name,
		open = false,
		size = '1.125rem'
	}: { name: EntityIcon; open?: boolean; size?: string } = $props();
</script>

<svg
	class="icon"
	viewBox="0 0 24 24"
	width={size}
	height={size}
	aria-hidden="true"
	fill="none"
	stroke="currentColor"
	stroke-width="2"
	stroke-linecap="round"
	stroke-linejoin="round"
	data-icon={name}
	data-open={open}
>
	{#if name === 'temperature'}
		<path d="M14 14.76V4a2 2 0 0 0-4 0v10.76a4 4 0 1 0 4 0z" />
	{:else if name === 'humidity'}
		<path d="M12 3s6 6.5 6 11a6 6 0 0 1-12 0c0-4.5 6-11 6-11z" />
	{:else if name === 'power'}
		<path d="M13 2 4 14h7l-1 8 9-12h-7z" />
	{:else if name === 'battery'}
		<rect x="2" y="7" width="17" height="10" rx="2" />
		<path d="M22 11v2M6 10v4" />
	{:else if name === 'door' && open}
		<path d="M3 21h18M6 21V3h12v18" />
		<path d="M6 3l7 2.5V21M10.5 12h.01" />
	{:else if name === 'door'}
		<path d="M6 21V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v17M3 21h18M14.5 12h.01" />
	{:else if name === 'window'}
		<rect x="4" y="3" width="16" height="18" rx="1" />
		<path d="M12 3v18M4 12h16" />
	{:else if name === 'motion'}
		<circle cx="12" cy="12" r="2" />
		<path
			d="M7.8 7.8a6 6 0 0 0 0 8.4M16.2 7.8a6 6 0 0 1 0 8.4M4.9 4.9a10 10 0 0 0 0 14.2M19.1 4.9a10 10 0 0 1 0 14.2"
		/>
	{:else if name === 'light'}
		<path
			d="M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.4 1 1.1 1 1.9V16h5v-.2c0-.8.4-1.5 1-1.9A6 6 0 0 0 12 3z"
		/>
	{:else if name === 'switch'}
		<rect x="2" y="7" width="20" height="10" rx="5" />
		<circle cx="16" cy="12" r="2.5" />
	{:else if name === 'lock'}
		<rect x="5" y="11" width="14" height="10" rx="2" />
		{#if open}
			<path d="M8 11V7a4 4 0 0 1 7.75-1.4" />
		{:else}
			<path d="M8 11V7a4 4 0 0 1 8 0v4" />
		{/if}
	{:else if name === 'person'}
		<circle cx="12" cy="8" r="4" />
		<path d="M4 21a8 8 0 0 1 16 0" />
	{:else if name === 'fan'}
		<circle cx="12" cy="12" r="1.5" />
		<path
			d="M12 10.5C10 7 10.5 3 13 3s3.5 3.5 0 7.5M13.3 12.8c4 .2 7 2.7 5.8 4.9s-4.6.9-6.3-3.9M10.7 12.8c-2 3.5-5.7 5-7 2.9s1.3-4.6 6.3-5.4"
		/>
	{:else if name === 'cover' && open}
		<path d="M3 3h18M5 3v18M19 3v18M5 7h14" />
	{:else if name === 'cover'}
		<path d="M3 3h18M5 3v18h14V3M5 8h14M5 13h14M12 13v4" />
	{:else if name === 'thermostat'}
		<rect x="4" y="3" width="16" height="18" rx="4" />
		<circle cx="12" cy="12" r="4" />
		<path d="M12 12l2-2M12 6.5h.01" />
	{:else if name === 'camera'}
		<path d="M3 8a2 2 0 0 1 2-2h2l1.5-2h7L17 6h2a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
		<circle cx="12" cy="13" r="3.5" />
	{:else}
		<circle cx="12" cy="12" r="9" />
		<circle cx="12" cy="12" r="3" />
	{/if}
</svg>

<style>
	.icon {
		flex-shrink: 0;
		color: var(--muted);
	}
</style>
