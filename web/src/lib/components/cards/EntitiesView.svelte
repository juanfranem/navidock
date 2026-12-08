<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import { entityValue, type Entities, type Entity } from '#lib/integrations/entities.js';
	import EntityIcon from './EntityIcon.svelte';

	/**
	 * The `entities` view (ADR 0031): one row per entity with its icon, name
	 * and value (translated word, or the state in the UI locale with its
	 * unit). Binary and toggle rows also show an on/off pill, read-only until
	 * M6b makes toggles actionable.
	 */
	let { entities, title }: { entities: Entities; title: string } = $props();

	/** The full name and the id, for the tooltip of a cut name. */
	const fullName = (e: Entity): string => (e.name === e.id ? e.id : `${e.name} (${e.id})`);
	/** Open, opening and unlocked rows draw the open form of their icon. */
	const isOpen = (e: Entity): boolean =>
		e.stateKey === 'open' || e.stateKey === 'opening' || e.stateKey === 'unlocked';
</script>

<div class="entities">
	<h3 class="title">{title}</h3>
	<!-- A scrollable region takes the focus so keyboards can scroll it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="scroll" role="region" aria-label={$t('entities.list', { title })} tabindex="0">
		<ul class="items">
			{#each entities.items as e, i (i)}
				{@const value = entityValue(e, $locale, $t)}
				<li class="row" data-status={e.status} data-testid="entity">
					<EntityIcon name={e.icon} open={isOpen(e)} />
					<span class="name" title={fullName(e)}>{e.status === 'not_found' ? e.id : e.name}</span>
					<span class="value" title={value}>{value}</span>
					{#if e.on !== undefined}
						<span
							class="pill"
							class:on={e.on}
							title={$t(e.on ? 'entities.on' : 'entities.off')}
							data-testid="entity-pill"
							data-on={e.on}
						></span>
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
		align-items: center;
		gap: 0.5rem;
		min-width: 0;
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
		border-radius: 0.5rem;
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
	}
</style>
