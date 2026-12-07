<script lang="ts">
	import { t } from '#lib/i18n/index.js';
	import { condition, conditionKey } from '#lib/integrations/views.js';

	/** A weather condition (ADR 0017) drawn inline; the label is the translated name. */
	let { name, size = '1.5rem' }: { name: string | undefined; size?: string } = $props();

	const c = $derived(condition(name));
</script>

<span
	class="condition"
	role="img"
	aria-label={$t(conditionKey(name))}
	title={$t(conditionKey(name))}
>
	<svg
		viewBox="0 0 24 24"
		width={size}
		height={size}
		aria-hidden="true"
		fill="none"
		stroke="currentColor"
		stroke-width="1.75"
		stroke-linecap="round"
		stroke-linejoin="round"
		data-condition={c}
	>
		{#if c === 'clear'}
			<circle cx="12" cy="12" r="4" />
			<path
				d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"
			/>
		{:else if c === 'partly-cloudy'}
			<path d="M8 3v1.5M3.5 8H5M4.8 4.8l1 1M11.2 4.8l-1 1" />
			<path d="M5.5 10.5A3 3 0 0 1 11 8" />
			<path d="M8 20h9a4 4 0 0 0 0-8 5 5 0 0 0-9.6 1.5A3.3 3.3 0 0 0 8 20Z" />
		{:else if c === 'cloudy'}
			<path d="M7 19h10a4.5 4.5 0 0 0 0-9 6 6 0 0 0-11.4 2A3.6 3.6 0 0 0 7 19Z" />
		{:else if c === 'overcast'}
			<path d="M6 13h9a3.5 3.5 0 0 0 0-7 5 5 0 0 0-9.4 1.6A2.8 2.8 0 0 0 6 13Z" />
			<path d="M8 20h10a3.5 3.5 0 0 0 0-7h-.5" />
			<path d="M8 20a3 3 0 0 1-1-5.8" />
		{:else if c === 'fog'}
			<path d="M7 11h10a4 4 0 0 0 0-8 5 5 0 0 0-9.6 1.6A3.2 3.2 0 0 0 7 11Z" />
			<path d="M3 15h18M5 18.5h14M8 22h8" />
		{:else if c === 'drizzle'}
			<path d="M7 14h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 14Z" />
			<path d="M8 18v.5M12 18v.5M16 18v.5M10 21v.5M14 21v.5" />
		{:else if c === 'rain'}
			<path d="M7 14h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 14Z" />
			<path d="M8 17l-1 4M12 17l-1 4M16 17l-1 4" />
		{:else if c === 'showers'}
			<path d="M8 3v1.5M3.5 7.5H5M4.8 4.3l1 1" />
			<path d="M5.5 10A3 3 0 0 1 10.5 7" />
			<path d="M8 15h9a3.5 3.5 0 0 0 0-7 4.5 4.5 0 0 0-8.7 1.4A2.8 2.8 0 0 0 8 15Z" />
			<path d="M10 18l-1 3M14 18l-1 3" />
		{:else if c === 'thunderstorm'}
			<path d="M7 13h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 13Z" />
			<path d="M13 13l-3 4.5h4L11 22" />
		{:else if c === 'snow'}
			<path d="M7 13h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 13Z" />
			<path d="M8 17v4M6.3 18l3.4 2M6.3 20l3.4-2M16 17v4M14.3 18l3.4 2M14.3 20l3.4-2" />
		{:else if c === 'sleet'}
			<path d="M7 13h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 13Z" />
			<path d="M8 16l-1 3.5M16 16l-1 3.5M12 17v4M10.5 18l3 2M10.5 20l3-2" />
		{:else if c === 'hail'}
			<path d="M7 13h10a4 4 0 0 0 0-8 5.5 5.5 0 0 0-10.5 1.7A3.2 3.2 0 0 0 7 13Z" />
			<circle cx="8" cy="18" r="1" />
			<circle cx="12" cy="20.5" r="1" />
			<circle cx="16" cy="18" r="1" />
		{:else if c === 'windy'}
			<path d="M3 8h10a3 3 0 1 0-3-3" />
			<path d="M3 12h15a3 3 0 1 1-3 3" />
			<path d="M3 16h7" />
		{:else}
			<circle cx="12" cy="12" r="9" />
			<path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6V14M12 17.5v.01" />
		{/if}
	</svg>
</span>

<style>
	.condition {
		display: inline-flex;
		flex-shrink: 0;
		line-height: 0;
	}
</style>
