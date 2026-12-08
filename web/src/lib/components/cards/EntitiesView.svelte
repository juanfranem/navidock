<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import { entityValue, type Entities } from '#lib/integrations/entities.js';
	import EntityIcon from './EntityIcon.svelte';

	/**
	 * The `entities` view (ADR 0031): one row per entity with its icon, name
	 * and value (translated word, or the state in the UI locale with its
	 * unit). Binary and toggle rows also show an on/off pill, read-only until
	 * M6b makes toggles actionable.
	 */
	let { entities, title }: { entities: Entities; title: string } = $props();
</script>

<div class="entities">
	<h3 class="title">{title}</h3>
	<ul class="items">
		{#each entities.items as e, i (i)}
			{@const value = entityValue(e, $locale, $t)}
			<li class="row" data-status={e.status} data-testid="entity">
				<EntityIcon name={e.icon} />
				<span class="name" title={e.id}>{e.status === 'not_found' ? e.id : e.name}</span>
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

<style>
	.entities {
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
	.items {
		display: grid;
		gap: 0.375rem;
		margin: 0;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	.row {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-width: 0;
	}
	.name {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		font-size: 0.875rem;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.value {
		flex-shrink: 1;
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
		border: 1px solid var(--border);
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
</style>
