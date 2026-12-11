<script lang="ts">
	import { safeHref } from '#lib/config/links.js';
	import { locale, t } from '#lib/i18n/index.js';
	import {
		cardImageTarget,
		cardImageURL,
		listTitle,
		percent,
		relativeTime,
		type ProgressItem
	} from '#lib/integrations/views.js';
	import type { ActionName, CardActions, Manifest } from '#lib/api/integrations.js';
	import StateIcon from './StateIcon.svelte';

	/**
	 * The `progress` view (ADR 0024): things under way, as text, plus a small
	 * cover beside a row that has one (ADR 0064), loaded from the card's own
	 * image route. A cover that fails to load is left out: the row stays text.
	 * With `actions` (ADR 0073, M17b, only for users who may act) a row whose id
	 * has actions gets Pause / Resume, and the target "queue" a Pause all /
	 * Resume all pair above the list. Neither asks first; the card owns the
	 * request.
	 */
	let {
		items,
		now,
		cardId = '',
		frozen = false,
		manifest,
		actions,
		disabled = false,
		busy = null,
		rowError = null,
		onAction
	}: {
		items: ProgressItem[];
		now: number;
		cardId?: string;
		/** Edit mode: no cover is requested. */
		frozen?: boolean;
		manifest?: Manifest;
		actions?: CardActions;
		/** The card's controls are disabled (a request or its cool-down). */
		disabled?: boolean;
		/** The target whose request is running. */
		busy?: string | null;
		/** A failed action's message, shown under its row. */
		rowError?: { target: string; text: string } | null;
		onAction?: (target: string, action: ActionName) => void;
	} = $props();

	const ORDER: ActionName[] = ['pause', 'resume', 'pauseAll', 'resumeAll'];
	/** The target of the whole queue, as the server lists it. */
	const QUEUE = 'queue';
	/** The actions a target offers, in a fixed order: only what the server listed. */
	const actionsOf = (target?: string): ActionName[] => {
		if (!onAction || !actions || !target || !Object.hasOwn(actions, target)) return [];
		const acts = actions[target];
		return ORDER.filter((a) => acts.includes(a));
	};
	const queueActs = $derived(actionsOf(QUEUE));

	function click(target: string, action: ActionName) {
		if (!disabled) onAction?.(target, action);
	}

	/** Covers that failed to load, by target. */
	let failed = $state<Record<string, true>>({});
</script>

{#if queueActs.length > 0}
	<div class="acts queue-acts">
		{#each queueActs as a (a)}
			<button
				type="button"
				class="act"
				aria-busy={busy === QUEUE}
				aria-disabled={disabled}
				data-testid="progress-action"
				onclick={() => click(QUEUE, a)}
			>
				{$t(`actions.${a}`)}
			</button>
		{/each}
	</div>
	{#if rowError && rowError.target === QUEUE}
		<span class="row-error" role="alert">{rowError.text}</span>
	{/if}
{/if}
<ul class="progress-list">
	{#each items as item, i (i)}
		{@const title = listTitle(item, manifest, $locale)}
		{@const acts = actionsOf(item.id)}
		{@const href = item.url ? safeHref(item.url) : undefined}
		{@const ends = item.eta ? relativeTime(item.eta, now, $locale) : ''}
		{@const target = cardImageTarget(item.image)}
		{@const cover = target && !frozen && !failed[target] ? cardImageURL(cardId, target) : undefined}
		<li data-state={item.state} class:has-cover={cover}>
			{#if cover && target}
				<img
					class="cover {item.shape ?? 'poster'}"
					src={cover}
					alt=""
					loading="lazy"
					decoding="async"
					width="40"
					height={item.shape === 'square' ? 40 : 60}
					onerror={() => (failed[target] = true)}
				/>
			{/if}
			<div class="main">
				<div class="head">
					{#if item.state}<StateIcon state={item.state} />{/if}
					{#if href}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- external link from the service, not an app route -->
						<a {href} target="_blank" rel="noopener noreferrer" title={item.summary}>
							{title}
						</a>
					{:else}
						<span class="title" title={item.summary}>{title}</span>
					{/if}
				</div>
				{#if item.subtitle}<span class="sub">{item.subtitle}</span>{/if}
				{#if item.progress !== undefined}
					<div class="bar">
						<progress
							max="100"
							value={item.progress}
							aria-label={$t('integration.progressOf', { title })}
						></progress>
						<span class="pct" aria-hidden="true">{percent(item.progress, $locale)}</span>
					</div>
				{/if}
				{#if item.eta && ends}
					<span class="sub">
						<time datetime={item.eta}>{$t('integration.eta', { when: ends })}</time>
					</span>
				{/if}
				{#if item.id && acts.length > 0}
					<span class="acts">
						{#each acts as a (a)}
							<button
								type="button"
								class="act"
								aria-label={$t('actions.label', { action: $t(`actions.${a}`), name: title })}
								aria-busy={busy === item.id}
								aria-disabled={disabled}
								data-testid="progress-action"
								onclick={() => click(item.id!, a)}
							>
								{$t(`actions.${a}`)}
							</button>
						{/each}
					</span>
				{/if}
				{#if rowError && item.id && rowError.target === item.id}
					<span class="row-error" role="alert">{rowError.text}</span>
				{/if}
			</div>
		</li>
	{/each}
</ul>

<style>
	.progress-list {
		display: grid;
		/* minmax(0, …): the default <progress> width must not widen the card. */
		grid-template-columns: minmax(0, 1fr);
		gap: 0.625rem;
		margin: 0;
		padding: 0;
		list-style: none;
		font-size: 0.875rem;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		min-width: 0;
	}
	/* A cover beside the row (ADR 0064); without one the row is as it was. */
	li.has-cover {
		grid-template-columns: 2.5rem minmax(0, 1fr);
		gap: 0.5rem;
		align-items: start;
	}
	.main {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.125rem;
		min-width: 0;
	}
	.cover {
		display: block;
		width: 2.5rem;
		height: auto;
		border-radius: var(--radius-xs);
		background: var(--border);
		object-fit: cover;
	}
	.cover.poster {
		aspect-ratio: 2 / 3;
	}
	.cover.square {
		aspect-ratio: 1;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 0.375rem;
		min-width: 0;
	}
	a,
	.title {
		min-width: 0;
		overflow: hidden;
		color: inherit;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	a {
		text-decoration: none;
	}
	a:hover,
	a:focus-visible {
		text-decoration: underline;
	}
	.sub {
		overflow: hidden;
		color: var(--muted);
		font-size: 0.75rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.bar {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	progress {
		flex: 1;
		width: 0;
		min-width: 0;
		height: 0.375rem;
		border: 0;
		border-radius: 999px;
		background: var(--border);
		accent-color: var(--accent);
		appearance: none;
		overflow: hidden;
	}
	progress::-webkit-progress-bar {
		border-radius: 999px;
		background: var(--border);
	}
	progress::-webkit-progress-value {
		border-radius: 999px;
		background: var(--accent);
		transition: width var(--motion-base) var(--ease-out);
	}
	progress::-moz-progress-bar {
		border-radius: 999px;
		background: var(--accent);
	}
	li[data-state='paused'] progress::-webkit-progress-value {
		background: var(--muted);
	}
	li[data-state='paused'] progress::-moz-progress-bar {
		background: var(--muted);
	}
	.acts {
		display: flex;
		justify-content: flex-end;
		gap: 0.375rem;
	}
	.queue-acts {
		margin-bottom: 0.5rem;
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
		color: var(--danger);
		font-size: 0.75rem;
		overflow-wrap: anywhere;
	}
	.pct {
		flex-shrink: 0;
		color: var(--muted);
		font-size: 0.75rem;
		font-variant-numeric: tabular-nums;
	}
</style>
