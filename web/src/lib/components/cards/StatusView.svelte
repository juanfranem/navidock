<script lang="ts">
	import { tick } from 'svelte';
	import type { ActionName, CardActions } from '#lib/api/integrations.js';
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
	 * formatted in the UI locale. With `actions` (ADR 0043, only for users who
	 * may act) a row whose id has actions gets Start / Stop / Restart buttons;
	 * stop and restart ask first in a dialog. The card owns the request, so
	 * this view only reports confirmed clicks.
	 */
	let {
		status,
		title,
		actions,
		disabled = false,
		busy = null,
		rowError = null,
		noteOf,
		onAction
	}: {
		status: Status;
		title: string;
		actions?: CardActions;
		/**
		 * Every control of the card is disabled (a request or its cool-down):
		 * aria-disabled, so a control used from the keyboard keeps the focus.
		 */
		disabled?: boolean;
		/** The target whose request is running. */
		busy?: string | null;
		/** A failed action's message, shown under its row. */
		rowError?: { target: string; text: string } | null;
		/** What a confirmed action does upstream, shown under the question ('' for none). */
		noteOf?: (action: ActionName) => string;
		onAction?: (target: string, action: ActionName) => void;
	} = $props();
	const uid = $props.id();

	const ORDER: ActionName[] = ['start', 'stop', 'restart'];
	/** The actions a row offers, in a fixed order: only ids the server listed. */
	const actionsOf = (row: StatusRow): ActionName[] => {
		if (!onAction || !actions || !row.id || !Object.hasOwn(actions, row.id)) return [];
		const acts = actions[row.id];
		return ORDER.filter((a) => acts.includes(a));
	};

	/** Stop and restart wait here for the user's confirmation. */
	let pending = $state<{ target: string; action: 'stop' | 'restart'; name: string } | null>(null);
	let dialog = $state<HTMLDialogElement>();
	let cancel = $state<HTMLButtonElement>();
	const note = $derived(pending ? (noteOf?.(pending.action) ?? '') : '');

	async function click(row: StatusRow, action: ActionName) {
		if (disabled || !row.id) return;
		if (action === 'stop' || action === 'restart') {
			pending = { target: row.id, action, name: row.name };
			// Let the dialog's content render before it opens and takes the focus.
			await tick();
			dialog?.showModal();
			cancel?.focus();
			return;
		}
		onAction?.(row.id, action);
	}

	function confirm() {
		const p = pending;
		dialog?.close();
		if (p) onAction?.(p.target, p.action);
	}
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
			{@const acts = actionsOf(row)}
			<li class="row">
				{@render name(row)}
				{@render details(row)}
				{#if acts.length > 0}
					<span class="acts">
						{#each acts as a, j (j)}
							<button
								type="button"
								class="act"
								aria-label={$t('actions.label', { action: $t(`actions.${a}`), name: row.name })}
								aria-busy={busy === row.id}
								aria-disabled={disabled}
								data-testid="status-action"
								onclick={() => click(row, a)}
							>
								{$t(`actions.${a}`)}
							</button>
						{/each}
					</span>
				{/if}
				{#if rowError && row.id && rowError.target === row.id}
					<span class="row-error" role="alert">{rowError.text}</span>
				{/if}
			</li>
		{/each}
	</ul>
</div>

{#if onAction}
	<dialog
		bind:this={dialog}
		class="confirm"
		aria-labelledby="{uid}-question"
		aria-describedby={note ? `${uid}-note` : undefined}
		onclose={() => (pending = null)}
	>
		{#if pending}
			<p class="question" id="{uid}-question">
				{$t(`actions.confirm.${pending.action}`, { name: pending.name })}
			</p>
			{#if note}
				<p class="note" id="{uid}-note">{note}</p>
			{/if}
			<div class="buttons">
				<button type="button" bind:this={cancel} onclick={() => dialog?.close()}>
					{$t('actions.cancel')}
				</button>
				<button type="button" class="danger" onclick={confirm}>
					{$t(`actions.${pending.action}`)}
				</button>
			</div>
		{/if}
	</dialog>
{/if}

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
	/* Action buttons: their own line, at the end. */
	.acts {
		display: flex;
		grid-column: 1 / -1;
		justify-content: flex-end;
		gap: 0.375rem;
	}
	.act {
		min-height: 1.5rem;
		padding: 0.125rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--bg);
		color: inherit;
		font: inherit;
		font-size: 0.75rem;
		cursor: pointer;
	}
	.act[aria-disabled='true'] {
		cursor: default;
		opacity: 0.6;
	}
	.act:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	.row-error {
		grid-column: 1 / -1;
		color: var(--danger);
		font-size: 0.75rem;
		overflow-wrap: anywhere;
	}
	.confirm {
		max-width: min(24rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	.question {
		margin: 0 0 1rem;
		font-weight: 600;
		overflow-wrap: anywhere;
	}
	.note {
		margin: -0.5rem 0 1rem;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.buttons button {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.buttons .danger {
		border-color: var(--danger);
		background: var(--danger);
		color: #fff;
	}
	/* Without a bar the temperature sits at the end of the line. */
	.temp {
		margin-left: auto;
	}
</style>
