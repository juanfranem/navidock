<script lang="ts">
	import type { Card, SectionLayout } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { integrationText } from '#lib/integrations/text.js';
	import { valuesState } from '#lib/integrations/values.svelte.js';
	import { errorKey, readForecast, readList } from '#lib/integrations/views.js';
	import ConditionIcon from './ConditionIcon.svelte';
	import ForecastView from './ForecastView.svelte';
	import ListView from './ListView.svelte';
	import StatView from './StatView.svelte';

	/**
	 * An integration card (ADR 0017): the card type's view, or its stat summary
	 * with the `stat` variant and in list sections. Values come from the board's
	 * poll; until the first one arrives the card shows a skeleton.
	 */
	let { card, layout }: { card: Card; layout: SectionLayout } = $props();

	const entry = $derived(catalogState.lookup(card.type));
	const title = $derived(
		entry ? integrationText(entry.manifest, entry.spec.labelKey, $locale) : card.type
	);
	const result = $derived(valuesState.results[card.id]);
	const value = $derived(result?.value ?? null);
	const list = $derived(entry?.spec.view === 'list' && value ? readList(value.data) : null);
	const forecast = $derived(
		entry?.spec.view === 'forecast' && value ? readForecast(value.data) : null
	);
	const stat = $derived(entry?.spec.stat ? value?.stat : undefined);
	const readable = $derived(list !== null || forecast !== null);
	// Relative times are counted from when this value arrived.
	const now = $derived(result ? Date.now() : 0);
	const errorText = $derived(
		result?.error
			? $t(errorKey(result.error.code), { status: result.error.status ?? '' })
			: value && !readable
				? $t('integration.error.invalid_value')
				: ''
	);
	const empty = $derived(
		(list !== null && list.length === 0) || (forecast !== null && forecast.days.length === 0)
	);
</script>

<div
	class="card card-face integration"
	class:row={layout === 'list'}
	data-view={entry?.spec.view}
	aria-busy={!result}
	data-testid="integration"
>
	{#if !result}
		<div class="skeleton" data-testid="integration-loading">
			<span class="sr-only">{$t('integration.loading')}</span>
			<span class="bar"></span><span class="bar short"></span><span class="bar"></span>
		</div>
	{:else}
		{#if value && readable}
			<div class="body" class:dimmed={!!result.error} data-testid="integration-value">
				{#if layout === 'list'}
					{#if stat}
						<StatView {stat} row />
					{:else}
						<span class="row-title">{forecast?.place || title}</span>
						{#if list?.[0]}
							<span class="row-text">{list[0].title}</span>
						{:else if forecast?.days[0]}
							{@const d = forecast.days[0]}
							<span class="row-text">
								<ConditionIcon name={d.condition} size="1.25rem" />{d.max}° / {d.min}°
							</span>
						{/if}
					{/if}
				{:else if card.variant === 'stat' && stat}
					<StatView {stat} />
				{:else}
					<h3 class="title">{forecast?.place || title}</h3>
					{#if empty}
						<p class="muted">{$t('integration.empty')}</p>
					{:else if list}
						<div class="scroll"><ListView items={list} {now} /></div>
					{:else if forecast}
						<ForecastView {forecast} />
					{/if}
				{/if}
			</div>
		{:else if layout !== 'list'}
			<h3 class="title">{title}</h3>
		{/if}
		{#if errorText}
			<p class="error" role="status" data-testid="integration-error">{errorText}</p>
		{/if}
	{/if}
</div>

<style>
	.card {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		height: 100%;
		padding: 0.75rem;
		border-radius: 0.75rem;
		background: var(--card-bg);
		overflow: hidden;
	}
	.body {
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 0.5rem;
		min-height: 0;
	}
	.dimmed {
		opacity: 0.5;
	}
	.title {
		margin: 0;
		overflow: hidden;
		font-size: 0.875rem;
		font-weight: 600;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.scroll {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
	}
	.muted {
		margin: 0;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.error {
		margin: 0;
		color: var(--danger);
		font-size: 0.8125rem;
	}
	.row .body {
		flex-direction: row;
		align-items: center;
		justify-content: space-between;
	}
	.row-title,
	.row-text {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
		min-width: 0;
		overflow: hidden;
		font-size: 0.875rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.row-text {
		color: var(--muted);
	}
	.skeleton {
		display: grid;
		gap: 0.5rem;
	}
	.bar {
		height: 0.75rem;
		border-radius: 0.25rem;
		background: var(--border);
		animation: pulse 1.5s ease-in-out infinite;
	}
	.bar.short {
		width: 60%;
	}
	@keyframes pulse {
		50% {
			opacity: 0.4;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.bar {
			animation: none;
		}
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
