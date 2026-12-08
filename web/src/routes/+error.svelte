<script lang="ts">
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { t } from '#lib/i18n/index.js';
</script>

<div class="error">
	<h1>{page.status}</h1>
	<p data-testid="error-message">
		{page.status === 404 ? $t('error.notFound') : $t('error.generic')}
	</p>
	<a href={resolve('/')}>{$t('error.backHome')}</a>
</div>

<style>
	.error {
		font-family: var(--font, system-ui, sans-serif);
		max-width: 40rem;
		margin: 4rem auto;
		padding: 0 1rem;
	}
</style>
