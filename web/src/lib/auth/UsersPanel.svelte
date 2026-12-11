<script lang="ts">
	import { tick } from 'svelte';
	import { deleteUser, listUsers, unlinkUserSSO, type UserEntry } from '#lib/api/auth.js';
	import { t, type MessageKey } from '#lib/i18n/index.js';
	import { toasts } from '#lib/toast/toasts.svelte.js';
	import AddUserDialog from './AddUserDialog.svelte';
	import { authMessage, type Message } from './messages.js';
	import ResetPasswordDialog from './ResetPasswordDialog.svelte';

	/**
	 * The users list in "Users & login" (M3c). Changes go to the server at
	 * once, not on Apply. `self` is the signed-in user: their own password is
	 * changed from the account menu, because it needs the current one.
	 */
	let { self, onremovedself }: { self: string | null; onremovedself: () => void } = $props();

	let users = $state<UserEntry[] | null>(null);
	let message = $state<Message | null>(null);
	let notice = $state<{ key: MessageKey; name: string } | null>(null);
	let form = $state<{ kind: 'add' } | { kind: 'reset'; name: string } | null>(null);
	let addButton = $state<HTMLButtonElement>();

	/** The error stays next to the list and is also said in a toast. */
	function fail(m: Message) {
		message = m;
		toasts.push({ kind: 'error', text: $t(m.key, m.params) });
	}

	async function load() {
		const res = await listUsers();
		if (res.ok) users = res.value;
		else fail(authMessage(res.error));
	}
	void load();

	async function remove(name: string) {
		const mine = name === self;
		if (!confirm($t(mine ? 'auth.removeSelfConfirm' : 'auth.removeUserConfirm', { name }))) return;
		message = notice = null;
		const res = await deleteUser(name);
		if (!res.ok) {
			fail(authMessage(res.error));
			if (res.error.kind === 'unknown_user' || res.error.kind === 'last_user') await load();
			return;
		}
		if (mine) {
			onremovedself();
			return;
		}
		notice = { key: 'auth.userRemoved', name };
		toasts.push({ kind: 'ok', text: $t('auth.userRemoved', { name }) });
		await load();
		// The pressed button is gone: keep focus in the dialog.
		await tick();
		addButton?.focus();
	}

	// Removing someone's single sign-on link also signs them out (M3e).
	async function unlinkSSO(name: string) {
		if (!confirm($t('auth.ssoUnlinkUserConfirm', { name }))) return;
		message = notice = null;
		const res = await unlinkUserSSO(name);
		if (!res.ok) {
			fail(authMessage(res.error));
			if (res.error.kind === 'unknown_user') await load();
			return;
		}
		done('auth.ssoUnlinkedUser', name);
	}

	function done(key: MessageKey, name: string) {
		message = null;
		notice = { key, name };
		toasts.push({ kind: 'ok', text: $t(key, { name }) });
		void load();
	}
</script>

<section aria-labelledby="users-heading">
	<h3 id="users-heading">{$t('auth.users')}</h3>
	{#if users}
		<ul>
			{#each users as { name, linked } (name)}
				<li>
					<span class="name">
						{name}{#if name === self}<span class="you">{` (${$t('auth.you')})`}</span>{/if}
						{#if linked}<span class="linked">{$t('auth.ssoLinkedBadge')}</span>{/if}
					</span>
					{#if linked && name !== self}
						<button
							type="button"
							aria-label={$t('auth.ssoUnlinkFor', { name })}
							onclick={() => unlinkSSO(name)}
						>
							{$t('auth.ssoUnlink')}
						</button>
					{/if}
					{#if name !== self}
						<button
							type="button"
							aria-label={$t('auth.resetPasswordFor', { name })}
							onclick={() => (form = { kind: 'reset', name })}
						>
							{$t('auth.resetPassword')}
						</button>
					{/if}
					{#if users.length > 1}
						<button
							type="button"
							class="danger"
							aria-label={$t('auth.removeUserLabel', { name })}
							onclick={() => remove(name)}
						>
							{$t('auth.removeUser')}
						</button>
					{/if}
				</li>
			{/each}
		</ul>
		<button type="button" bind:this={addButton} onclick={() => (form = { kind: 'add' })}>
			{$t('auth.addUser')}
		</button>
	{:else if !message}
		<p class="hint">{$t('auth.loading')}</p>
	{/if}
	<p role="status" class="hint">
		{#if notice}{$t(notice.key, { name: notice.name })}{/if}
	</p>
	{#if message}<p class="error" role="alert">{$t(message.key, message.params)}</p>{/if}
</section>

{#if form?.kind === 'add'}
	<AddUserDialog
		onadded={(name: string) => done('auth.userAdded', name)}
		onclose={() => (form = null)}
	/>
{:else if form?.kind === 'reset'}
	{@const name = form.name}
	<ResetPasswordDialog
		{name}
		ondone={() => done('auth.passwordReset', name)}
		onclose={() => (form = null)}
	/>
{/if}

<style>
	section {
		margin: 1rem 0;
		padding-top: 0.75rem;
		border-top: 1px solid var(--border);
	}
	h3 {
		margin: 0 0 0.5rem;
		font-size: 1rem;
	}
	ul {
		margin: 0 0 0.75rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		padding: 0.25rem 0;
	}
	.name {
		/* Long names push the buttons to their own line instead of breaking up. */
		flex: 1 1 10rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.you {
		color: var(--muted);
	}
	.linked {
		margin-left: 0.5rem;
		padding: 0 0.375rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.75rem;
		/* Kept whole: a long translation moves to the next line instead of splitting its border. */
		display: inline-block;
		white-space: nowrap;
	}
	button {
		padding: 0.25rem 0.625rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		font-size: 0.875rem;
		cursor: pointer;
	}
	.danger {
		border-color: var(--danger);
		color: var(--danger);
	}
	p {
		margin: 0.5rem 0 0;
	}
</style>
