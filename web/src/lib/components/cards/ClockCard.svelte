<script lang="ts">
	import type { ClockOptions } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { formatClock, formatZones, startTicking } from './clock.js';

	let { options }: { options: ClockOptions } = $props();

	let now = $state(new Date());

	// One timer per card, on the second or the minute; the cleanup stops it
	// when the card goes away or the seconds option changes.
	$effect(() =>
		startTicking((d) => {
			now = d;
		}, options.showSeconds === true)
	);

	const rows = $derived(formatZones(now, options, $locale));
	const world = $derived(rows.length > 0);
	const face = $derived(world ? null : formatClock(now, options, $locale));
	// The time shrinks to fit the card: by its number of characters across,
	// and by the lines shown above and below it down.
	const extra = $derived((options.label ? 1 : 0) + (face?.date ? 1 : 0));
</script>

<div
	class="card card-face clock"
	class:world
	data-testid="clock"
	style:--chars={face?.time.length ?? 5}
	style:--extra={extra}
>
	{#if world}
		<ul class="rows">
			{#each rows as row, i (i)}
				<li data-testid="clock-row">
					<span class="city">
						<span class="name" title={row.label}>{row.label}</span>
						{#if row.face?.date}<span class="date" data-testid="clock-row-date">
								{row.face.date}
							</span>{/if}
					</span>
					{#if row.face}
						<time class="rtime" datetime={now.toISOString()} data-testid="clock-row-time">
							{row.face.time}
						</time>
					{:else}
						<span class="error" role="alert" data-testid="clock-row-error">
							{$t('clock.invalidZone', { zone: row.timeZone })}
						</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else if face}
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
	.time {
		font-size: max(
			0.875rem,
			min(
				3rem,
				calc((100cqi - 1.5rem) / (var(--chars) * 0.62)),
				calc((100cqb - 1rem - var(--extra) * 1rem) / 1.1)
			)
		);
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
		line-height: 1rem;
		flex: none;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.world {
		justify-content: flex-start;
		overflow-y: auto;
	}
	.rows {
		width: 100%;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.rows li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		padding: 0.25rem 0;
		text-align: left;
	}
	.rows li + li {
		border-top: 1px solid var(--border);
	}
	.city {
		display: flex;
		flex-direction: column;
		min-width: 0;
	}
	.name {
		overflow: hidden;
		font-weight: 600;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.rtime {
		flex: none;
		font-size: 1.25rem;
		font-variant-numeric: tabular-nums;
		font-weight: 600;
		white-space: nowrap;
	}
	.error {
		color: var(--danger);
		font-size: 0.875rem;
		overflow-wrap: anywhere;
	}
</style>
