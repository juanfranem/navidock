<script lang="ts">
	import FormDialog from '#lib/edit/FormDialog.svelte';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import type { Message } from './messages.js';
	import { startLink } from './sso.js';

	/** Asks for the current password before linking single sign-on (#51 = A):
	 * a borrowed session alone cannot add a way into the account. Other
	 * failures go to onerror and the dialog closes. */
	let {
		name,
		provider,
		onerror,
		onclose
	}: { name: string; provider: string; onerror: (m: Message) => void; onclose: () => void } =
		$props();

	let password = $state('');
	let error = $state<MessageKey | null>(null);

	async function apply(): Promise<boolean> {
		error = null;
		const res = await startLink(password);
		password = '';
		if (res === 'wrong_password') {
			error = 'auth.wrongCurrent';
			return false;
		}
		if (res) onerror(res);
		return true;
	}
</script>

<FormDialog title={$t('auth.ssoLink')} onapply={apply} {onclose}>
	<p>{$t('auth.ssoLinkPrompt', { name: provider })}</p>
	<input type="text" name="username" autocomplete="username" value={name} hidden readonly />
	<label>
		{$t('auth.currentPassword')}
		<input
			type="password"
			autocomplete="current-password"
			bind:value={password}
			aria-invalid={error ? 'true' : undefined}
			aria-describedby={error ? 'link-password-error' : undefined}
		/>
	</label>
	{#if error}<span class="error" id="link-password-error">{$t(error)}</span>{/if}
</FormDialog>
