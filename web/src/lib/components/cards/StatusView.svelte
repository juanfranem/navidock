<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale, t } from '#lib/i18n/index.js';
	import {
		formatTemp,
		formatUsage,
		stateKey,
		usagePercent,
		type Status,
		type StatusRow
	} from '#lib/integrations/status.js';

	/**
	 * The `status` view (ADR 0042): the summary row as a header, then one row
	 * per item with a coloured dot and the translated state (never colour
	 * alone), a usage bar with "used / total" and the temperature, all
	 * formatted in the UI locale.
	 */
	let { status, title }: { status: Status; title: string } = $props();
</script>

{#snippet details(row: StatusRow)}
	<span class="state" data-state={row.state}>
		<span class="dot" aria-hidden="true"></span>{$t(stateKey(row.state))}
	</span>
	{#if row.usage || row.temp !== undefined}
		<span class="line">
			{#if row.usage}
				{@const usage = formatUsage(row.usage, $locale)}
				{@const pct = usagePercent(row.usage)}
				<span
					class="meter"
					role="meter"
					aria-label={row.name}
					aria-valuemin={0}
					aria-valuemax={100}
					aria-valuenow={pct}
					aria-valuetext={$t('status.usage', { usage })}
				>
					<span class="fill" style:width="{pct}%"></span>
				</span>
				<span class="meta">{usage}</span>
			{/if}
			{#if row.temp !== undefined}
				{@const temp = formatTemp(row.temp, $locale)}
				<span class="meta temp" title={$t('status.temp', { temp })}>{temp}</span>
			{/if}
		</span>
	{/if}
{/snippet}

{#snippet name(row: StatusRow)}
	{@const href = row.url ? safeHref(row.url) : undefined}
	{#if href}
		<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
		<a class="name" {href} target="_blank" rel="noopener noreferrer">{row.name}</a>
	{:else}
		<span class="name">{row.name}</span>
	{/if}
{/snippet}

<div class="status">
	{#if status.summary}
		<div class="row summary" data-testid="status-summary">
			<h3 class="name">{status.summary.name}</h3>
			{@render details(status.summary)}
		</div>
	{:else}
		<h3 class="title">{title}</h3>
	{/if}
	<ul class="items">
		{#each status.items as row, i (i)}
			<li class="row">
				{@render name(row)}
				{@render details(row)}
			</li>
		{/each}
	</ul>
</div>

<style>
	.status {
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 0.5rem;
		min-height: 0;
		font-size: 0.8125rem;
	}
	.items {
		display: grid;
		gap: 0.375rem;
		margin: 0;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-items: center;
		column-gap: 0.5rem;
		row-gap: 0.125rem;
	}
	.summary {
		padding-bottom: 0.375rem;
		border-bottom: 1px solid var(--border);
	}
	.name {
		grid-area: 1 / 1;
	}
	.name,
	.title {
		min-width: 0;
		margin: 0;
		overflow: hidden;
		color: inherit;
		font-size: 0.875rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	h3 {
		font-weight: 600;
	}
	a.name {
		text-decoration: none;
	}
	a.name:hover,
	a.name:focus-visible {
		text-decoration: underline;
	}
	.state {
		display: inline-flex;
		grid-area: 1 / 2;
		justify-self: end;
		align-items: center;
		gap: 0.25rem;
		color: var(--muted);
		white-space: nowrap;
	}
	.dot {
		width: 0.5rem;
		height: 0.5rem;
		border-radius: 50%;
		background: var(--muted);
	}
	[data-state='ok'] .dot,
	[data-state='running'] .dot {
		background: var(--ok);
	}
	[data-state='paused'] .dot,
	[data-state='warning'] .dot {
		background: #d97706;
	}
	[data-state='error'] .dot {
		background: var(--danger);
	}
	[data-state='error'] {
		color: var(--danger);
	}
	[data-state='stopped'] .dot {
		background: #9ca3af;
	}
	[data-state='unknown'] .dot {
		border: 1px solid var(--muted);
		background: transparent;
	}
	/* Second line: usage bar, "used / total" and temperature. */
	.line {
		display: flex;
		grid-column: 1 / -1;
		align-items: center;
		gap: 0.5rem;
	}
	.meter {
		flex: 1;
		min-width: 2rem;
		height: 0.375rem;
		border-radius: 0.1875rem;
		background: var(--border);
		overflow: hidden;
	}
	.fill {
		display: block;
		height: 100%;
		background: var(--accent);
	}
	.meta {
		color: var(--muted);
		white-space: nowrap;
	}
	/* Without a bar the temperature sits at the end of the line. */
	.temp {
		margin-left: auto;
	}
</style>
