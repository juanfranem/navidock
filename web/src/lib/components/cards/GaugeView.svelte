<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import type { ActionName, CardActions } from '#lib/api/integrations.js';
	import {
		BLOCKING_TARGET,
		blockingActions,
		gaugeText,
		uptime,
		type GaugeItem
	} from '#lib/integrations/gauge.js';
	import { levelKey } from '#lib/integrations/views.js';
	import LevelIcon from './LevelIcon.svelte';

	/**
	 * The `gauge` view (ADR 0059): one round meter per item, a wrapping grid.
	 * Each meter is a `role="meter"` with the label as its name and a value
	 * text that says what is shown plus the level for warnings and errors. The
	 * ring is inline SVG coloured by theme tokens; a level also shows its
	 * icon, so it is never told by colour alone. In a narrow card each meter is
	 * one row: small ring, label, then the text. The list scrolls inside the
	 * card (by keyboard too); its bottom edge fades. `upSince` (ADR 0068) adds
	 * a line under the meters (outside their scrolling frame), counted from `now`, with the boot time in its
	 * title.
	 */
	let {
		items,
		labelOf,
		title,
		upSince,
		now = 0,
		actions,
		disabled = false,
		busy = null,
		rowError = null,
		onAction
	}: {
		items: GaugeItem[];
		labelOf: (item: GaugeItem) => string;
		title: string;
		upSince?: string;
		now?: number;
		actions?: CardActions;
		/** The card's controls are disabled (a request or its cool-down). */
		disabled?: boolean;
		/** The target whose request is running. */
		busy?: string | null;
		/** A failed action's message. */
		rowError?: { target: string; text: string } | null;
		onAction?: (target: string, action: ActionName) => void;
	} = $props();

	// Pause / resume DNS blocking (ADR 0073, M17c): only what the server listed
	// for this user; no confirmation, the card owns the request.
	const blocking = $derived(onAction ? blockingActions(actions) : []);

	const alarming = (item: GaugeItem) => item.level === 'warning' || item.level === 'error';
	const valueText = (item: GaugeItem) => {
		const shown = gaugeText(item, $locale);
		return item.level && alarming(item)
			? $t('gauge.valueText', { text: shown, level: $t(levelKey(item.level)) })
			: shown;
	};
	const bootTime = $derived(
		upSince
			? new Intl.DateTimeFormat($locale, { dateStyle: 'medium', timeStyle: 'short' }).format(
					new Date(upSince)
				)
			: ''
	);
</script>

<!-- A scrolling region must be reachable by keyboard. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="frame" role="region" tabindex="0" aria-label={$t('gauge.region', { title })}>
	<div class="gauges">
		{#each items as item, i (i)}
			{@const label = labelOf(item)}
			<div
				class="gauge"
				role="meter"
				aria-label={label}
				aria-valuemin="0"
				aria-valuemax="100"
				aria-valuenow={item.percent}
				aria-valuetext={valueText(item)}
				data-level={item.level}
				data-testid="gauge"
			>
				<svg class="ring" viewBox="0 0 36 36" aria-hidden="true">
					<circle class="track" cx="18" cy="18" r="16" pathLength="100" />
					{#if item.percent > 0}
						<circle
							class="fill"
							cx="18"
							cy="18"
							r="16"
							pathLength="100"
							stroke-dasharray="{item.percent} 100"
							transform="rotate(-90 18 18)"
						/>
					{/if}
				</svg>
				<span class="middle" aria-hidden="true" title={gaugeText(item, $locale)}>
					{gaugeText(item, $locale)}
				</span>
				<span class="label" title={label}>
					{#if item.level && alarming(item)}<LevelIcon level={item.level} size="0.75rem" />{/if}
					<span class="label-text">{label}</span>
				</span>
			</div>
		{/each}
	</div>
</div>
{#if blocking.length > 0}
	<div class="acts">
		{#each blocking as a (a)}
			<button
				type="button"
				class="act"
				aria-busy={busy === BLOCKING_TARGET}
				aria-disabled={disabled}
				data-testid="gauge-action"
				data-action={a}
				onclick={() => {
					if (!disabled) onAction?.(BLOCKING_TARGET, a);
				}}
			>
				{$t(`actions.${a}`)}
			</button>
		{/each}
	</div>
	{#if rowError && rowError.target === BLOCKING_TARGET}
		<span class="row-error" role="alert">{rowError.text}</span>
	{/if}
{/if}
{#if upSince}
	<p class="uptime" title={bootTime} data-testid="gauge-uptime">
		{$t('gauge.upFor', { duration: uptime(upSince, now || Date.now(), $locale) })}
	</p>
{/if}

<style>
	/* The layout follows the card's width, not the window's. */
	.frame {
		flex: 1;
		min-height: 0;
		overflow-y: auto;
		container-type: inline-size;
		mask-image: linear-gradient(to bottom, #000 calc(100% - 0.75rem), transparent);
	}
	.frame:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.gauges {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(5.5rem, 1fr));
		gap: 0.75rem;
		/* Room under the last row, so it clears the fade when scrolled to. */
		padding-bottom: 0.75rem;
	}
	.gauge {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		justify-items: center;
		gap: 0.25rem;
		min-width: 0;
	}
	.ring {
		grid-area: 1 / 1;
		width: 100%;
		max-width: 5rem;
		fill: none;
		stroke-width: 4;
	}
	.track {
		stroke: var(--border);
	}
	.fill {
		stroke: var(--accent);
		transition: stroke-dasharray var(--motion-base) var(--ease-out);
	}
	[data-level='warning'] .fill {
		stroke: color-mix(in srgb, var(--danger) 55%, var(--ok));
	}
	[data-level='error'] .fill {
		stroke: var(--danger);
	}
	.middle {
		grid-area: 1 / 1;
		place-self: center;
		max-width: 62%;
		overflow: hidden;
		font-size: 0.8125rem;
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.label {
		display: inline-flex;
		align-items: center;
		gap: 0.25rem;
		max-width: 100%;
		color: var(--muted);
		font-size: 0.75rem;
	}
	.label-text {
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.acts {
		display: flex;
		flex-shrink: 0;
		flex-wrap: wrap;
		justify-content: center;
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
		flex-shrink: 0;
		color: var(--danger);
		font-size: 0.75rem;
		overflow-wrap: anywhere;
		text-align: center;
	}
	/* Under the scrolling meters, so it is always in view. */
	.uptime {
		flex-shrink: 0;
		margin: 0;
		color: var(--muted);
		font-size: 0.75rem;
		text-align: center;
	}
	/* Narrow cards: one row per meter, a small ring, the label, then the text. */
	@container (max-width: 15rem) {
		.gauges {
			grid-template-columns: minmax(0, 1fr);
			gap: 0.375rem;
		}
		.gauge {
			grid-template-columns: 1.75rem minmax(0, 1fr) auto;
			align-items: center;
			justify-items: start;
			gap: 0.5rem;
		}
		.ring {
			grid-area: 1 / 1;
			width: 1.75rem;
		}
		.label {
			grid-area: 1 / 2;
			font-size: 0.875rem;
		}
		.middle {
			grid-area: 1 / 3;
			place-self: center end;
			max-width: none;
			font-size: 0.875rem;
		}
	}
</style>
