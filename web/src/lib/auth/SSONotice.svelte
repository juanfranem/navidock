<script lang="ts">
	import { onMount } from 'svelte';
	import { replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { ssoErrorMessage } from '#lib/auth/messages.js';
	import { t, type MessageKey } from '#lib/i18n/index.js';

	// Linking single sign-on comes back to the dashboard with `sso=linked`
	// or `sso_error=<code>` (M3e): show it once, then drop it from the address
	// bar. Only codes looked up in the i18n table are shown, never the value.
	let message = $state<{ key: MessageKey; error: boolean } | null>(null);

	onMount(() => {
		const params = page.url.searchParams;
		const code = params.get('sso_error');
		if (code !== null) message = { key: ssoErrorMessage(code), error: true };
		else if (params.get('sso') === 'linked') message = { key: 'auth.ssoLinked', error: false };
		if (!params.has('sso_error') && !params.has('sso')) return;
		const url = new URL(page.url.href);
		url.searchParams.delete('sso_error');
		url.searchParams.delete('sso');
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- the current page, minus two parameters
		void replaceState(url, page.state);
	});
</script>

{#if message}
	<p class={message.error ? 'error' : 'ok'} role={message.error ? 'alert' : 'status'}>
		{$t(message.key)}
		<button type="button" aria-label={$t('auth.ssoDismiss')} onclick={() => (message = null)}>
			×
		</button>
	</p>
{/if}

<style>
	p {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		margin: 0;
		padding: 0.5rem 1rem;
		border-bottom: 1px solid var(--border);
		font-size: 0.875rem;
	}
	.error {
		color: var(--danger);
	}
	button {
		padding: 0 0.5rem;
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-size: 1.125rem;
		cursor: pointer;
	}
</style>
