<script lang="ts">
	import { linkSSO, logout, unlinkSSO } from '#lib/api/auth.js';
	import { authMessage, type Message } from '#lib/auth/messages.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { t } from '#lib/i18n/index.js';

	/** local: a NaviDock account (not a user named by the reverse proxy), so it
	 * can sign out, change its password and link single sign-on here.
	 * sso: the configured provider (M3e); linked: this account is linked to it. */
	let {
		name,
		local = true,
		sso = null,
		linked = false
	}: { name: string; local?: boolean; sso?: { name: string } | null; linked?: boolean } = $props();

	let ssoError = $state<Message | null>(null);

	let menu = $state<HTMLDetailsElement>();
	let changing = $state(false);
	let changed = $state(false);

	// The layout reacts to the new session: sign-in page or guest dashboard.
	async function signOut() {
		if (menu) menu.open = false;
		changed = false;
		await logout();
		await sessionState.load();
	}

	// Escape closes the menu and gives focus back to its button.
	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && menu?.open) {
			menu.open = false;
			menu.querySelector('summary')?.focus();
		}
	}

	// The confirmation goes away after a few seconds.
	$effect(() => {
		if (!changed) return;
		const id = setTimeout(() => (changed = false), 5000);
		return () => clearTimeout(id);
	});

	// Linking goes through the provider: the server answers with its URL and
	// the browser comes back to /?sso=linked (or an sso_error).
	async function link() {
		if (menu) menu.open = false;
		ssoError = null;
		const r = await linkSSO();
		if (r.ok) location.assign(r.value);
		// 503: the provider cannot be reached.
		else ssoError = r.error.kind === 'busy' ? { key: 'auth.ssoUnavailable' } : authMessage(r.error);
	}

	async function unlink() {
		if (menu) menu.open = false;
		ssoError = null;
		if (!sso || !confirm($t('auth.ssoUnlinkConfirm', { name: sso.name }))) return;
		const r = await unlinkSSO();
		if (!r.ok) ssoError = authMessage(r.error);
		await sessionState.load();
	}

	function openChange() {
		if (menu) menu.open = false;
		changed = false;
		changing = true;
	}
</script>

<svelte:window {onkeydown} />

{#if local}
	<details class="user" bind:this={menu}>
		<summary aria-label={$t('auth.userMenu', { name })}>
			{name} <span aria-hidden="true">▾</span>
		</summary>
		<div class="items">
			<button type="button" onclick={openChange}>{$t('auth.changePassword')}</button>
			{#if sso && linked}
				<button type="button" onclick={unlink}>{$t('auth.ssoUnlink')}</button>
			{:else if sso}
				<button type="button" onclick={link}>{$t('auth.ssoLink')}</button>
			{/if}
			<button type="button" onclick={signOut}>{$t('auth.signOut')}</button>
		</div>
	</details>
{:else}
	<!-- Signed in by the reverse proxy: signing out and the password live there. -->
	<span class="user name" data-testid="proxy-user">{name}</span>
{/if}
{#if changed}
	<p class="notice" role="status">{$t('auth.passwordChanged')}</p>
{/if}
{#if ssoError}
	<p class="error" role="alert">{$t(ssoError.key, ssoError.params)}</p>
{/if}
{#if changing}
	{#await import('./PasswordDialog.svelte') then { default: PasswordDialog }}
		<PasswordDialog {name} onchanged={() => (changed = true)} onclose={() => (changing = false)} />
	{/await}
{/if}

<style>
	/* Always at the end of its header line, so the right-aligned menu
	   never runs off the left edge when the header wraps. */
	.user {
		position: relative;
		margin-left: auto;
	}
	summary,
	.name {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: 0.5rem;
		cursor: pointer;
		list-style: none;
	}
	summary::-webkit-details-marker {
		display: none;
	}
	.items {
		position: absolute;
		right: 0;
		z-index: 20; /* above the sticky edit toolbar (10) */
		display: grid;
		min-width: 12rem;
		max-width: calc(100vw - 2rem);
		margin-top: 0.25rem;
		padding: 0.25rem;
		border: 1px solid var(--border);
		border-radius: 0.5rem;
		background: var(--bg);
	}
	.items button {
		padding: 0.5rem 0.75rem;
		border: 0;
		border-radius: 0.375rem;
		background: none;
		color: inherit;
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.items button:hover,
	.items button:focus-visible {
		background: var(--card-bg);
	}
	.notice,
	.error {
		margin: 0;
		color: var(--muted);
		font-size: 0.875rem;
	}
	.error {
		color: var(--danger);
	}
</style>
