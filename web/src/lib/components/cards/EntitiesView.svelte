<script lang="ts">
	import { switchAction } from '#lib/api/actions.js';
	import type { ActionName, CardActions } from '#lib/api/integrations.js';
	import { locale, t } from '#lib/i18n/index.js';
	import {
		entityValue,
		formatPosition,
		formatTarget,
		type Entities,
		type Entity
	} from '#lib/integrations/entities.js';
	import EntityIcon from './EntityIcon.svelte';

	/**
	 * The `entities` view (ADR 0031): one row per entity with its icon, name
	 * and value (translated word, or the state in the UI locale with its
	 * unit). Binary and toggle rows also show an on/off pill. With `actions`
	 * (ADR 0043, only for users who may act) a toggle row's pill is a switch
	 * and scenes, scripts and buttons get a text button; the card owns the
	 * request, so this view only reports clicks.
	 */
	let {
		entities,
		title,
		actions,
		disabled = false,
		busy = null,
		rowError = null,
		onAction
	}: {
		entities: Entities;
		title: string;
		actions?: CardActions;
		/**
		 * Every control of the card is disabled (a request or its cool-down):
		 * aria-disabled, not the attribute, so a control used from the keyboard
		 * keeps the focus.
		 */
		disabled?: boolean;
		/** The target whose request is running. */
		busy?: string | null;
		/** A failed action's message, shown under its row. */
		rowError?: { target: string; text: string } | null;
		onAction?: (target: string, action: ActionName) => void;
	} = $props();

	/** The full name and the id, for the tooltip of a cut name. */
	const fullName = (e: Entity): string => (e.name === e.id ? e.id : `${e.name} (${e.id})`);
	/** Open, opening and unlocked rows draw the open form of their icon. */
	const isOpen = (e: Entity): boolean =>
		e.stateKey === 'open' || e.stateKey === 'opening' || e.stateKey === 'unlocked';

	/** The actions a row offers: only available rows the server listed. */
	const actionsOf = (e: Entity): ActionName[] =>
		onAction && actions && e.status === 'ok' && Object.hasOwn(actions, e.id) ? actions[e.id] : [];
	/** A toggle row is a switch when it can send the action for its shown state. */
	const isSwitch = (e: Entity, acts: ActionName[]): boolean =>
		e.kind === 'toggle' && acts.includes(switchAction(e.on));
	const BUTTONS: ActionName[] = ['activate', 'run', 'press'];
</script>

<div class="entities">
	<h3 class="title">{title}</h3>
	<!-- A scrollable region takes the focus so keyboards can scroll it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={$t('entities.list', { title })} tabindex="0">
		<ul class="items">
			{#each entities.items as e, i (i)}
				{@const value = entityValue(e, $locale, $t)}
				{@const acts = actionsOf(e)}
				{@const target = formatTarget(e, $locale)}
				{@const position = formatPosition(e, $locale)}
				{@const name = e.status === 'not_found' ? e.id : e.name}
				<li class="row" data-status={e.status} data-testid="entity">
					<EntityIcon name={e.icon} open={isOpen(e)} />
					<span class="name" title={fullName(e)}>{name}</span>
					<span
						class="value"
						title={[value, target && `→ ${target}`, position && `· ${position}`]
							.filter(Boolean)
							.join(' ')}
					>
						{value}{#if target}&nbsp;<span aria-hidden="true">→</span>&nbsp;<span class="sr-only">
								{$t('entities.target')}&nbsp;
							</span>{target}{/if}{#if position}&nbsp;·&nbsp;{position}{/if}
					</span>
					{#if e.activity}
						<span class="activity" data-testid="entity-activity">
							{$t(`entities.activity.${e.activity}`)}
						</span>
					{/if}
					{#each BUTTONS.filter((a) => acts.includes(a)) as a (a)}
						<button
							type="button"
							class="act"
							aria-label={$t('actions.label', { action: $t(`actions.${a}`), name })}
							aria-busy={busy === e.id}
							aria-disabled={disabled}
							data-testid="entity-action"
							onclick={() => !disabled && onAction?.(e.id, a)}
						>
							{$t(`actions.${a}`)}
						</button>
					{/each}
					{#if isSwitch(e, acts)}
						<button
							type="button"
							role="switch"
							class="pill switch"
							class:on={e.on}
							aria-checked={e.on === true}
							aria-label={name}
							aria-busy={busy === e.id}
							title={$t(e.on ? 'entities.on' : 'entities.off')}
							aria-disabled={disabled}
							data-testid="entity-switch"
							data-on={e.on}
							onclick={() => !disabled && onAction?.(e.id, switchAction(e.on))}
						></button>
					{:else if e.on !== undefined}
						<span
							class="pill"
							class:on={e.on}
							title={$t(e.on ? 'entities.on' : 'entities.off')}
							data-testid="entity-pill"
							data-on={e.on}
						></span>
					{/if}
					{#if rowError && rowError.target === e.id}
						<span class="row-error" role="alert" data-testid="entity-error">{rowError.text}</span>
					{/if}
				</li>
			{/each}
		</ul>
	</div>
</div>

<style>
	.entities {
		container-type: inline-size;
		display: flex;
		flex: 1;
		flex-direction: column;
		gap: 0.5rem;
		min-height: 0;
		font-size: 0.8125rem;
	}
	.title {
		flex-shrink: 0;
		margin: 0;
		overflow: hidden;
		font-size: 0.875rem;
		font-weight: 600;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.scroll {
		min-height: 0;
		overflow-y: auto;
	}
	.items {
		display: grid;
		gap: 0.375rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		min-width: 0;
	}
	.row-error {
		flex-basis: 100%;
		color: var(--danger);
		font-size: 0.75rem;
		overflow-wrap: anywhere;
	}
	.act {
		flex-shrink: 0;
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
	.switch {
		padding: 0;
		cursor: pointer;
	}
	/* A 24 px tall touch target around the 16 px track. */
	.switch::before {
		position: absolute;
		inset: -0.25rem -0.125rem;
		content: '';
	}
	.act[aria-disabled='true'],
	.switch[aria-disabled='true'] {
		cursor: default;
		opacity: 0.6;
	}
	.act:focus-visible,
	.switch:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
	}
	/* The name keeps at least 6 characters; the value gives way after that. */
	.name {
		flex: 1 1 0;
		min-width: 6ch;
		overflow: hidden;
		font-size: 0.875rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.value {
		flex: 0 1 auto;
		min-width: 0;
		max-width: 50%;
		overflow: hidden;
		color: var(--muted);
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.activity {
		flex-shrink: 0;
		padding: 0 0.375rem;
		border: 1px solid var(--border);
		border-radius: 999px;
		color: var(--muted);
		font-size: 0.6875rem;
		white-space: nowrap;
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
	/* Unavailable or missing: muted text, still readable (WCAG AA). */
	[data-status='unavailable'] .name,
	[data-status='not_found'] .name {
		color: var(--muted);
	}
	[data-status='not_found'] .value {
		color: var(--danger);
	}
	/* A small switch: track and knob, knob right and filled when on. */
	.pill {
		position: relative;
		flex-shrink: 0;
		width: 1.75rem;
		height: 1rem;
		/* --muted: at least 3:1 against the card in light and dark. */
		border: 1px solid var(--muted);
		border-radius: 999px;
		background: var(--bg);
	}
	.pill::after {
		position: absolute;
		top: 0.125rem;
		left: 0.125rem;
		width: 0.625rem;
		height: 0.625rem;
		border-radius: 50%;
		background: var(--muted);
		content: '';
	}
	.pill.on {
		border-color: var(--accent);
		background: var(--accent);
	}
	.pill.on::after {
		left: auto;
		right: 0.125rem;
		background: var(--bg);
	}
	/* Narrow cards (a 2×2 on a wide board): the word already says on or off,
	   so the pill goes and the name gets the room. */
	@container (max-width: 12rem) {
		.row {
			gap: 0.375rem;
		}
		.pill {
			display: none;
		}
		/* A switch is a control, not a decoration: it stays. */
		.pill.switch {
			display: block;
		}
	}
</style>
