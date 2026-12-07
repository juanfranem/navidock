<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import { weekday, type Forecast } from '#lib/integrations/views.js';
	import ConditionIcon from './ConditionIcon.svelte';

	/** The `forecast` view (ADR 0017): one column per day. */
	let { forecast }: { forecast: Forecast } = $props();
</script>

<ol class="days">
	{#each forecast.days as day, i (i)}
		<li>
			<time class="day" datetime={day.date}>{weekday(day.date, $locale)}</time>
			<ConditionIcon name={day.condition} />
			<span class="temps" title={$t('integration.temps', { min: day.min, max: day.max })}>
				<span class="max">{day.max}°</span>
				<span class="min">{day.min}°</span>
			</span>
			{#if day.precipProb !== undefined}
				<span class="precip" title={$t('integration.precip', { p: day.precipProb })}>
					{day.precipProb}%
				</span>
			{/if}
		</li>
	{/each}
</ol>

<style>
	.days {
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: minmax(2.75rem, 1fr);
		gap: 0.25rem;
		margin: 0;
		padding: 0;
		overflow-x: auto;
		list-style: none;
		text-align: center;
		font-size: 0.8125rem;
	}
	li {
		display: grid;
		justify-items: center;
		gap: 0.25rem;
	}
	.day {
		color: var(--muted);
		text-transform: capitalize;
	}
	.temps {
		display: flex;
		gap: 0.25rem;
	}
	.max {
		font-weight: 600;
	}
	.min,
	.precip {
		color: var(--muted);
	}
</style>
