<script lang="ts">
	import type { MouseEventHandler } from 'svelte/elements';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import type { ServiceStatus } from '#lib/integrations/serviceGroups.js';

	/** A service of the Connections grid (M22g): logo, name, how many connections, and the status as text. */
	let {
		id,
		category,
		name,
		count,
		status,
		onclick
	}: {
		id: string;
		category?: string;
		name: string;
		count: number;
		status: ServiceStatus;
		onclick?: MouseEventHandler<HTMLButtonElement>;
	} = $props();

	const STATUS_KEYS: Record<ServiceStatus, MessageKey> = {
		connected: 'connections.status.connected',
		attention: 'connections.status.attention',
		none: 'connections.status.none'
	};
	const countText = $derived(
		count === 0
			? $t('connections.count.zero')
			: count === 1
				? $t('connections.count.one')
				: $t('connections.count.other', { n: count })
	);
</script>

<button
	type="button"
	class="service"
	data-testid="service-tile"
	data-service-id={id}
	data-status={status}
	{onclick}
>
	<ServiceLogo manifest={{ id, category, name }} size={32} />
	<span class="text">
		<strong title={name}>{name}</strong>
		<span class="meta">{countText}</span>
		<span class="status" class:warn={status === 'attention'} class:ok={status === 'connected'}>
			{$t(STATUS_KEYS[status])}
		</span>
	</span>
</button>

<style>
	.service {
		display: flex;
		align-items: center;
		gap: 0.625rem;
		width: 100%;
		padding: 0.5rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		text-align: start;
		cursor: pointer;
	}
	.text {
		display: grid;
		min-width: 0;
		gap: 0.125rem;
		font-size: 0.875rem;
	}
	strong {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.meta,
	.status {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	.status.warn {
		color: var(--danger);
		font-weight: 600;
	}
	.status.ok {
		color: inherit;
	}
</style>
