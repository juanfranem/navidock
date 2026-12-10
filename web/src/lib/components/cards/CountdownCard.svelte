<script lang="ts">
	import type { CountdownOptions } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { isTimeZone, targetInstant } from '#lib/config/time.js';
	import { startTicking } from './clock.js';
	import { formatRemaining, remainingParts } from './countdown.js';

	let { options }: { options: CountdownOptions } = $props();

	let now = $state(new Date());

	// One timer per card, on the minute: the countdown shows no seconds.
	$effect(() =>
		startTicking((d) => {
			now = d;
		}, false)
	);

	const zone = $derived(options.timeZone ?? '');
	const badZone = $derived(zone !== '' && !isTimeZone(zone));
	const instant = $derived(badZone ? null : targetInstant(options.target ?? '', zone));
	const remaining = $derived(instant === null ? null : remainingParts(instant - now.getTime()));
	const text = $derived(remaining ? formatRemaining(remaining, $locale) : null);
</script>

<div class="card card-face countdown" data-testid="countdown">
	{#if remaining && text}
		{#if options.title}<span class="title" title={options.title}>{options.title}</span>{/if}
		{#if remaining.done}
			<span class="value done" data-testid="countdown-done">{$t('countdown.done')}</span>
		{:else}
			<span class="value" data-testid="countdown-value">
				<span class="days">{text.days}</span>
				<span class="rest">{text.hours} {text.minutes}</span>
			</span>
		{/if}
	{:else}
		<span class="error" role="alert" data-testid="countdown-error">
			{badZone ? $t('clock.invalidZone', { zone }) : $t('countdown.invalidTarget')}
		</span>
	{/if}
</div>

<style>
	.card {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		height: 100%;
		container-type: size;
		padding: 0.5rem 0.75rem;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		overflow: hidden;
		text-align: center;
	}
	.value {
		display: flex;
		flex-direction: column;
		align-items: center;
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		line-height: 1.15;
	}
	.days {
		font-size: clamp(1rem, min(14cqi, 28cqb), 2.5rem);
		white-space: nowrap;
	}
	.rest {
		color: var(--muted);
		font-size: clamp(0.875rem, min(8cqi, 16cqb), 1.25rem);
		white-space: nowrap;
	}
	.done {
		font-size: 1.5rem;
	}
	.title {
		max-width: 100%;
		overflow: hidden;
		color: var(--muted);
		font-size: 0.8125rem;
		line-height: 1rem;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.error {
		color: var(--danger);
		font-size: 0.875rem;
		overflow-wrap: anywhere;
	}
</style>
