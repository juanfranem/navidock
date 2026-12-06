<script lang="ts">
	import { fetchHealth, type Health } from '#lib/api/health.js';
	import { t } from '#lib/i18n/index.js';

	let health = $state<Health | undefined>();

	$effect(() => {
		void fetchHealth().then((h) => (health = h));
	});
</script>

<main>
	<h1>{$t('app.title')}</h1>
	<p>{$t('app.tagline')}</p>
	<p role="status" data-testid="health">
		{#if health === undefined}
			{$t('health.checking')}
		{:else if health.ok}
			{$t('health.ok', { version: health.version })}
		{:else}
			{$t('health.error')}
		{/if}
	</p>
</main>

<style>
	main {
		font-family: system-ui, sans-serif;
		max-width: 40rem;
		margin: 4rem auto;
		padding: 0 1rem;
	}
</style>
