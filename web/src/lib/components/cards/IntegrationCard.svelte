<script lang="ts">
	import { onDestroy } from 'svelte';
	import { postCardAction } from '#lib/api/actions.js';
	import type { ActionName } from '#lib/api/integrations.js';
	import { canEdit } from '#lib/auth/rules.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { editMode, startEditing } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import type { Card, SectionLayout } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { integrationText } from '#lib/integrations/text.js';
	import { valuesState } from '#lib/integrations/values.svelte.js';
	import {
		actionErrorKey,
		errorMessageKey,
		PERMISSION_MARK,
		permissionName,
		splitPermission,
		failureCurrent,
		errorParams,
		listTitle,
		percent,
		readForecast,
		readImage,
		readList,
		readPosters,
		readProgress,
		type ListItem
	} from '#lib/integrations/views.js';
	import { readStatus, stateKey } from '#lib/integrations/status.js';
	import {
		countLabel,
		manifestKeys,
		readCounts,
		type CountItem
	} from '#lib/integrations/counts.js';
	import { entityStat, readEntities } from '#lib/integrations/entities.js';
	import {
		chartSummary,
		formatChartValue,
		readChart,
		seriesLabel,
		type ChartSeries
	} from '#lib/integrations/chart.js';
	import { gaugeLabel, readGauge, type GaugeItem } from '#lib/integrations/gauge.js';
	import ChartView from './ChartView.svelte';
	import ConditionIcon from './ConditionIcon.svelte';
	import CountNumber from './CountNumber.svelte';
	import CountsView from './CountsView.svelte';
	import EntitiesView from './EntitiesView.svelte';
	import ForecastView from './ForecastView.svelte';
	import GaugeView from './GaugeView.svelte';
	import ImageView from './ImageView.svelte';
	import ListView from './ListView.svelte';
	import PostersView from './PostersView.svelte';
	import ProgressView from './ProgressView.svelte';
	import StatView from './StatView.svelte';
	import StatusView from './StatusView.svelte';

	/**
	 * An integration card (ADR 0017): the card type's view, or its stat summary
	 * with the `stat` variant and in list sections. Values come from the board's
	 * poll; until the first one arrives the card shows a skeleton. A card whose
	 * plugin is not installed shows why the server cannot fetch it (ADR 0021).
	 */
	let { card, layout }: { card: Card; layout: SectionLayout } = $props();

	const entry = $derived(catalogState.lookup(card.type));
	const title = $derived(
		entry ? integrationText(entry.manifest, entry.spec.labelKey, $locale) : card.type
	);
	// Own properties only: ids such as "constructor" are valid card ids.
	const result = $derived(
		Object.hasOwn(valuesState.results, card.id) ? valuesState.results[card.id] : undefined
	);
	const value = $derived(result?.value ?? null);
	const list = $derived(
		entry?.spec.view === 'list' && value
			? readList(value.data, manifestKeys(entry.manifest), {
					remoteImages: entry.spec.remoteImages === true
				})
			: null
	);
	const itemTitle = (item: ListItem) => listTitle(item, entry?.manifest, $locale);
	const forecast = $derived(
		entry?.spec.view === 'forecast' && value ? readForecast(value.data) : null
	);
	const status = $derived(entry?.spec.view === 'status' && value ? readStatus(value.data) : null);
	// What a one-row status card shows: the summary, else the first item.
	const statusRow = $derived(status ? (status.summary ?? status.items[0]) : undefined);
	const progress = $derived(
		entry?.spec.view === 'progress' && value
			? readProgress(value.data, manifestKeys(entry.manifest))
			: null
	);
	const posters = $derived(
		entry?.spec.view === 'posters' && value ? readPosters(value.data) : null
	);
	const counts = $derived(
		entry?.spec.view === 'counts' && value
			? readCounts(value.data, manifestKeys(entry.manifest))
			: null
	);
	const countName = (item: CountItem) => countLabel(item, entry?.manifest, $locale);
	const gauge = $derived(
		entry?.spec.view === 'gauge' && value
			? readGauge(value.data, manifestKeys(entry.manifest))
			: null
	);
	const gaugeName = (item: GaugeItem) => gaugeLabel(item, entry?.manifest, $locale);
	const chart = $derived(
		entry?.spec.view === 'chart' && value
			? readChart(value.data, manifestKeys(entry.manifest))
			: null
	);
	const seriesName = (s: ChartSeries) => seriesLabel(s, entry?.manifest, $locale);
	// What a one-row chart card shows: the first line's last reading.
	const chartRow = $derived.by(() => {
		const s = chart?.series[0];
		const sum = s && chartSummary(s.points);
		if (!s || !sum) return null;
		const n = formatChartValue(sum.last, $locale);
		return { name: seriesName(s) || title, text: s.unit ? `${n}\u00a0${s.unit}` : n };
	});
	const entities = $derived(
		entry?.spec.view === 'entities' && value ? readEntities(value.data) : null
	);
	const image = $derived(entry?.spec.view === 'image' && value ? readImage(value.data) : null);
	// Without a label of its own, a stat is named after the card type (ADR 0024).
	const stat = $derived.by(() => {
		let s = entry?.spec.stat ? value?.stat : undefined;
		if (s?.labelKeys) {
			// Words of the integration's own texts, in the reader's language.
			const label = s.labelKeys
				.split(' ')
				.map((k) => integrationText(entry?.manifest, k, $locale))
				.join(', ');
			s = { ...s, label };
		}
		if (entities) return entityStat(entities, s, $locale, $t);
		return s && !s.label ? { ...s, label: title } : s;
	});
	const readable = $derived(
		list !== null ||
			forecast !== null ||
			progress !== null ||
			posters !== null ||
			status !== null ||
			counts !== null ||
			gauge !== null ||
			chart !== null ||
			entities !== null ||
			image !== null
	);
	// Relative times are counted from when this value arrived.
	const now = $derived(result ? Date.now() : 0);
	// No value yet because /api/values itself fails: say so instead of loading forever.
	const unreachable = $derived(!result && valuesState.failed);
	// A card whose connection has no key says where to set it (M4d3).
	const missingKey = $derived(!unreachable && result?.error?.code === 'missing_secret');
	/** The connection the card names, for the Connections button. */
	const connection = $derived.by(() => {
		const f = entry?.spec.fields.find((x) => x.type === 'connection');
		const opts = card.options as Record<string, unknown> | null;
		const v =
			f && opts && typeof opts === 'object' && Object.hasOwn(opts, f.key) ? opts[f.key] : '';
		return typeof v === 'string' ? v : '';
	});
	const errorText = $derived(
		unreachable
			? $t('integration.error.unknown')
			: missingKey
				? $t('connections.keyMissing')
				: result?.error
					? $t(errorMessageKey(result.error), errorParams(result.error, card.type))
					: value && !readable
						? $t('integration.error.invalid_value')
						: ''
	);
	// A missing permission is shown as code inside its sentence (ADR 0066): the
	// text is cut around the name, which is never put in as HTML.
	const permission = $derived(result?.error ? permissionName(result.error) : '');
	const permissionParts = $derived(
		result?.error && permission
			? splitPermission(
					$t(errorMessageKey(result.error), {
						...errorParams(result.error, card.type),
						permission: PERMISSION_MARK
					})
				)
			: null
	);
	// One row: in list sections, and in grid cells one row tall, where the full
	// view has no room (the stat variant fits on its own).
	const oneRow = $derived(layout === 'list' || (card.h === 1 && card.variant !== 'stat'));
	// Card actions (ADR 0043): offered by the server per caller, never in
	// edit mode. One request at a time per card, then a 1 s cool-down so the
	// UI does not hit the server's rate limit. No optimistic flip: the
	// action's result (or the next poll) shows the new state.
	const actions = $derived(editMode.editor ? undefined : result?.actions);
	let busy = $state<string | null>(null);
	let coolingDown = $state(false);
	let failure = $state<{
		target: string;
		code: string;
		status?: number;
		fetchedAt: string | null;
	} | null>(null);
	// Shown for 5 s, until the next act(), or until the card's value is
	// fetched again; a poll serving the same value does not clear it.
	const rowError = $derived(
		failure && failureCurrent(failure.fetchedAt, result)
			? {
					target: failure.target,
					text: $t(actionErrorKey(failure.code), {
						status: failure.status ?? '',
						id: card.type
					})
				}
			: null
	);
	let coolTimer: ReturnType<typeof setTimeout> | undefined;
	let errorTimer: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => {
		clearTimeout(coolTimer);
		clearTimeout(errorTimer);
	});
	// What a confirmed action does upstream: the manifest's optional
	// "<card type>.confirm.<action>" text (plain text, ADR 0015), or none.
	const noteOf = (action: ActionName): string => {
		const key = `${card.type}.confirm.${action}`;
		const text = integrationText(entry?.manifest, key, $locale);
		return text === key ? '' : text;
	};
	async function act(target: string, action: ActionName) {
		if (busy || coolingDown) return;
		busy = target;
		failure = null;
		const out = await postCardAction(card.id, target, action);
		busy = null;
		coolingDown = true;
		clearTimeout(coolTimer);
		coolTimer = setTimeout(() => (coolingDown = false), 1000);
		if (out.ok) {
			if (out.result) valuesState.results[card.id] = out.result;
			return;
		}
		failure = {
			target,
			code: out.code,
			status: out.status,
			fetchedAt: result?.fetchedAt ?? null
		};
		clearTimeout(errorTimer);
		errorTimer = setTimeout(() => (failure = null), 5000);
		// Signed out meanwhile: reload the session, which shows the login button.
		if (out.code === 'unauthenticated') void sessionState.load();
	}

	const empty = $derived(
		(list !== null && list.length === 0) ||
			(forecast !== null && forecast.days.length === 0) ||
			(status !== null && !status.summary && status.items.length === 0) ||
			(progress !== null && progress.length === 0) ||
			(posters !== null && posters.length === 0) ||
			(counts !== null && counts.items.length === 0) ||
			(gauge !== null && gauge.items.length === 0) ||
			(chart !== null && chart.series.length === 0)
	);
	/** An integration may word its own empty state with a manifest text "empty". */
	const emptyText = $derived.by(() => {
		const own = integrationText(entry?.manifest, 'empty', $locale);
		if (own !== 'empty') return own;
		return $t(progress ? 'integration.emptyProgress' : 'integration.empty');
	});
</script>

<div
	class="card card-face integration"
	class:row={oneRow}
	class:list={layout === 'list'}
	class:erred={!!errorText}
	data-view={entry?.spec.view}
	aria-busy={!result && !unreachable}
	data-testid="integration"
>
	{#if !result && !unreachable}
		<div class="skeleton" data-testid="integration-loading">
			<span class="sr-only">{$t('integration.loading')}</span>
			<span class="bar"></span><span class="bar short"></span><span class="bar"></span>
		</div>
	{:else}
		{#if value && readable}
			<div class="body" class:dimmed={!!result?.error} data-testid="integration-value">
				{#if oneRow}
					{#if stat}
						<StatView {stat} row />
					{:else if statusRow}
						<span class="row-title">{statusRow.name}</span>
						<span class="row-text">{$t(stateKey(statusRow.state))}</span>
					{:else}
						<span class="row-title" title={forecast?.place || title}>
							{forecast?.place || title}
						</span>
						{#if list?.[0]}
							<span class="row-text">{itemTitle(list[0])}</span>
						{:else if progress?.[0]}
							{@const p = progress[0]}
							<span class="row-text">
								{p.title}{#if p.progress !== undefined}&nbsp;· {percent(p.progress, $locale)}{/if}
							</span>
						{:else if posters?.[0]}
							<span class="row-text">{posters[0].title}</span>
						{:else if counts?.items[0]}
							{@const c = counts.items[0]}
							{@const name = countName(c)}
							<!-- The number is never cut: the label shrinks first. -->
							<span class="row-text count-row">
								<span class="count-label" title={name}>{name}</span>
								<span class="count-number"><CountNumber value={c.value} /></span>
							</span>
						{:else if gauge?.items[0]}
							{@const g = gauge.items[0]}
							{@const name = gaugeName(g)}
							<span class="row-text count-row">
								<span class="count-label" title={name}>{name}</span>
								<span class="count-number">{percent(g.percent, $locale)}</span>
							</span>
						{:else if chartRow}
							<span class="row-text count-row">
								<span class="count-label" title={chartRow.name}>{chartRow.name}</span>
								<span class="count-number">{chartRow.text}</span>
							</span>
						{:else if forecast?.days[0]}
							{@const d = forecast.days[0]}
							<span class="row-text">
								<ConditionIcon name={d.condition} size="1.25rem" />{d.max}° / {d.min}°
							</span>
						{/if}
					{/if}
				{:else if card.variant === 'stat' && stat}
					<StatView {stat} />
				{:else if status && !empty}
					<StatusView
						{status}
						{title}
						{actions}
						{busy}
						{rowError}
						{noteOf}
						disabled={busy !== null || coolingDown}
						onAction={act}
					/>
				{:else if entities}
					<EntitiesView
						{entities}
						{title}
						{actions}
						{busy}
						{rowError}
						disabled={busy !== null || coolingDown}
						onAction={act}
					/>
				{:else if image}
					<h3 class="title">{title}</h3>
					<ImageView {image} cardId={card.id} {title} interactive={!editMode.editor} />
				{:else}
					<h3 class="title">{forecast?.place || title}</h3>
					{#if empty}
						<p class="muted">
							{emptyText}
						</p>
					{:else if list}
						<div class="scroll">
							<ListView
								items={list}
								{now}
								titleOf={itemTitle}
								cardId={card.id}
								{actions}
								{busy}
								{rowError}
								{noteOf}
								disabled={busy !== null || coolingDown}
								onAction={act}
							/>
						</div>
					{:else if forecast}
						<ForecastView {forecast} />
					{:else if progress}
						<div class="scroll">
							<ProgressView
								items={progress}
								{now}
								cardId={card.id}
								manifest={entry?.manifest}
								{actions}
								{busy}
								{rowError}
								disabled={busy !== null || coolingDown}
								onAction={act}
							/>
						</div>
					{:else if posters}
						<div class="scroll">
							<PostersView
								items={posters}
								{now}
								cardId={card.id}
								version={result?.fetchedAt ?? ''}
							/>
						</div>
					{:else if counts}
						<CountsView items={counts.items} labelOf={countName} {title} />
					{:else if gauge}
						<GaugeView
							items={gauge.items}
							labelOf={gaugeName}
							{title}
							upSince={gauge.upSince}
							{now}
							{actions}
							{busy}
							{rowError}
							disabled={busy !== null || coolingDown}
							onAction={act}
						/>
					{:else if chart}
						<ChartView series={chart.series} labelOf={seriesName} {title} {now} />
					{/if}
				{/if}
			</div>
		{:else if oneRow}
			<span class="row-title">{title}</span>
		{:else}
			<h3 class="title">{title}</h3>
		{/if}
		{#if errorText}
			<p class="error" role="status" title={errorText} data-testid="integration-error">
				{#if permissionParts}{permissionParts[0]}<code>
						{permission}
					</code>{permissionParts[1]}{:else}{errorText}{/if}
			</p>
			{#if missingKey && !oneRow && canEdit(sessionState.current) && !configState.redacted}
				<button
					type="button"
					class="fix"
					disabled={configState.status !== 'ready' || editMode.loading}
					onclick={() => startEditing({ connection })}
				>
					{$t('connections.title')}
				</button>
			{/if}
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
		border-radius: var(--radius-lg);
		background: var(--card-bg);
		box-shadow: var(--card-shadow);
		overflow: hidden;
	}
	.body {
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 0.5rem;
		min-height: 0;
	}
	/* An old value under an error: faded, but still readable (WCAG AA). */
	.dimmed {
		opacity: 0.75;
	}
	.title {
		flex-shrink: 0;
		margin: 0;
		overflow: hidden;
		font-size: 0.875rem;
		font-weight: 600;
		/* Up to two lines, so a long card name such as "Upcoming (Sonarr,
		   Radarr, Lidarr)" is not cut in a card two units wide. */
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow-wrap: anywhere;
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
		flex-shrink: 0;
		margin: 0;
		overflow-wrap: anywhere;
		color: var(--danger);
		font-size: 0.8125rem;
	}
	/* One-row cells are short: the error gets two smaller lines (one in list
	   sections), clamped, with the whole text as a tooltip. */
	.row.erred {
		gap: 0.125rem;
		padding-block: 0.5rem;
	}
	.row .error {
		display: -webkit-box;
		overflow: hidden;
		font-size: 0.75rem;
		line-height: 1.2;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
	}
	.row.list .error {
		-webkit-line-clamp: 1;
		line-clamp: 1;
	}
	.row .body {
		flex-direction: row;
		align-items: center;
		justify-content: space-between;
	}
	.row-title {
		flex: 1;
	}
	.row-text {
		flex-shrink: 0;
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
	.count-row {
		flex-shrink: 1;
	}
	.count-label {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.count-number {
		flex-shrink: 0;
	}
	.skeleton {
		display: grid;
		gap: 0.5rem;
	}
	.bar {
		height: 0.75rem;
		border-radius: var(--radius-xs);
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
	.fix {
		align-self: flex-start;
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--bg);
		color: inherit;
		font: inherit;
		font-size: 0.8125rem;
		cursor: pointer;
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
