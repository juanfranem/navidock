<script lang="ts">
	import type { ClockOptions } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { formatClock, startTicking } from './clock.js';

	let { options }: { options: ClockOptions } = $props();

	let now = $state(new Date());

	// One timer per card, on the second or the minute; the cleanup stops it
	// when the card goes away or the seconds option changes.
	$effect(() =>
		startTicking((d) => {
			now = d;
		}, options.showSeconds === true)
	);

	const face = $derived(formatClock(now, options, $locale));
</script>

<div class="card card-face clock" data-testid="clock">
	{#if face}
		{#if options.label}<span class="label" title={options.label}>{options.label}</span>{/if}
		<time class="time" datetime={now.toISOString()} data-testid="clock-time">{face.time}</time>
		{#if face.date}<span class="date" data-testid="clock-date">{face.date}</span>{/if}
	{:else}
		<span class="error" role="alert" data-testid="clock-error">
			{$t('clock.invalidZone', { zone: options.timeZone ?? '' })}
		</span>
	{/if}
</div>

<style>
	.card {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 0.125rem;
		height: 100%;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-lg);
		background: var(--card-bg);
		box-shadow: var(--card-shadow);
		overflow: hidden;
		text-align: center;
	}
	.time {
		font-size: clamp(1.25rem, 18cqi, 3rem);
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		line-height: 1.1;
		white-space: nowrap;
	}
	.date,
	.label {
		max-width: 100%;
		overflow: hidden;
		color: var(--muted);
		font-size: 0.8125rem;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.error {
		color: var(--danger);
		font-size: 0.875rem;
		overflow-wrap: anywhere;
	}
</style>
