<script lang="ts">
	import { goto } from '$app/navigation';
	import { asset, resolve } from '$app/paths';
	import { page } from '$app/state';
	import icon from '#lib/assets/icon.png';
	import { fetchHealth, type Health } from '#lib/api/health.js';
	import BoardNav from '#lib/components/BoardNav.svelte';
	import UserMenu from '#lib/auth/UserMenu.svelte';
	import { canEdit, mustSignIn, showSignIn } from '#lib/auth/rules.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import { editMode, startEditing, stopEditing } from '#lib/config/mode.svelte.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { detectLocale, locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { applyTheme } from '#lib/theme/apply.js';
	import { pictureStyle } from '#lib/theme/picture.js';
	import Toaster from '#lib/toast/Toaster.svelte';
	import '#lib/theme/theme.css';
	import '#lib/components/cards/card.css';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	locale.set(detectLocale(navigator.languages));

	const onLogin = $derived(page.route.id === '/login');
	const loginHref = () =>
		`${resolve('/login')}?next=${encodeURIComponent(location.pathname + location.search)}`;

	void sessionState.load();

	// The session decides first: visitors who may not view go to the sign-in
	// page instead of loading the dashboard (ADR 0013 Q1). The dashboard is
	// (re)loaded whenever who is signed in changes: sign in, sign out, login
	// turned on or off.
	let loadedFor: string | undefined;
	$effect(() => {
		if (!sessionState.loaded || onLogin) return;
		const s = sessionState.current;
		// Signed out (or login turned on) while editing: the draft belongs to
		// the old session, so close the editor.
		if (!canEdit(s) && editMode.editor) stopEditing();
		if (mustSignIn(s)) {
			// Served before sign-in: this page's policy frames nothing (ADR 0084).
			configState.pageSawNoAccess();
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- loginHref() starts with resolve('/login')
			void goto(loginHref(), { replaceState: true });
			return;
		}
		const key = `${s.enabled}:${s.user?.name ?? ''}`;
		if (key !== loadedFor) {
			loadedFor = key;
			void configState.load();
			// The card types the server knows, for integration cards (ADR 0014).
			void catalogState.load();
		}
	});

	// A 401 means the session ended or login was turned on meanwhile: ask
	// again; the effect above then redirects or reloads.
	$effect(() => {
		if (configState.status === 'unauthenticated') void sessionState.load();
	});

	// The guest copy (ADR 0049) while the page thinks it may edit: the session
	// ended meanwhile (guest view on). Ask again, once per copy; the effect
	// above then reloads the dashboard for the new session.
	let refreshedFor = '';
	$effect(() => {
		if (!configState.redacted || !canEdit(sessionState.current)) return;
		if (refreshedFor === configState.etag) return;
		refreshedFor = configState.etag;
		void sessionState.load();
	});

	// Quick search (M22m): Ctrl+K / Cmd+K or the header button. The dialog's
	// code is a separate chunk, fetched on first use.
	let searchOpen = $state(false);
	function onWindowKeydown(e: KeyboardEvent) {
		if (e.key.toLowerCase() !== 'k' || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
		if (onLogin || editMode.editor || searchOpen || document.querySelector('dialog[open]')) return;
		// Ctrl+K in a text field is the field's own (kill line on macOS); Cmd+K is ours.
		if (!e.metaKey && e.target instanceof HTMLElement) {
			const el = e.target;
			if (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName)) return;
		}
		e.preventDefault();
		searchOpen = true;
	}

	let health = $state<Health | undefined>();
	void fetchHealth().then((h) => (health = h));

	$effect(() => {
		document.documentElement.lang = $locale;
	});

	// While editing, the theme follows the draft (live preview, ADR 0009).
	$effect(() => {
		const doc = editMode.editor?.draft ?? configState.doc;
		applyTheme(document.documentElement, doc?.settings?.theme);
	});

	// The uploaded background picture (ADR 0091): same-origin, version from the
	// config response, left out in safe mode like Custom CSS.
	$effect(() => {
		const root = document.documentElement;
		const picture = pictureStyle(configState.background, safeMode);
		if (picture) {
			root.style.setProperty(picture.property, picture.value);
			root.setAttribute(picture.attribute, '');
		} else {
			root.style.removeProperty('--page-picture');
			root.removeAttribute('data-nd-picture');
		}
	});

	// Custom CSS (ADR 0011) is our own /api/custom.css, linked only for the
	// saved document (the CSP forbids inline styles, so unsaved CSS cannot be
	// previewed). `v` changes with every save so the browser refetches it.
	// "?safe" in the address turns it off until the page is reloaded without it.
	const safeMode = new URLSearchParams(location.search).has('safe');
	// Back from linking single sign-on (M3e): its notice loads only then.
	const ssoReturn = /[?&]sso(_error)?=/.test(location.search);
	const customCssHref = $derived(
		!safeMode && configState.doc?.settings?.customCss
			? `/api/custom.css?v=${encodeURIComponent(configState.etag)}`
			: undefined
	);

	// A saved change to "load icons from other sites" needs the page's CSP to
	// change too, which only a reload gets (see configState.needsReload).
	$effect(() => {
		if (configState.needsReload && !editMode.editor) location.reload();
	});

	// While editing, the nav shows the draft (new and renamed boards).
	const boards = $derived(editMode.editor?.draft.boards ?? configState.doc?.boards ?? []);
	const activeSlug = $derived(
		page.params.slug ?? (page.route.id === '/' ? boards[0]?.slug : undefined)
	);
</script>

<svelte:window onkeydown={onWindowKeydown} />

<svelte:head>
	<link rel="icon" type="image/png" href={icon} />
	<link rel="apple-touch-icon" href={asset('apple-touch-icon.png')} />
	<title>{$t('app.title')}</title>
	{#if customCssHref}
		<link rel="stylesheet" href={customCssHref} />
	{/if}
</svelte:head>

{#if safeMode}
	<p class="safe" role="status">{$t('safe.notice')}</p>
{/if}

{#if onLogin}
	<main>
		{@render children()}
	</main>
{:else}
	<header>
		<a class="brand" href={resolve('/')}>
			<img src={icon} alt="" width="24" height="24" />{$t('app.title')}
		</a>
		<BoardNav {boards} {activeSlug} />
		{#if !editMode.editor}
			<button
				type="button"
				class="search"
				aria-label={$t('search.openLabel')}
				onclick={() => (searchOpen = true)}
			>
				{$t('search.open')}
			</button>
		{/if}
		{#if !editMode.editor && canEdit(sessionState.current) && !configState.redacted}
			<button
				type="button"
				class="edit"
				onclick={() => startEditing()}
				disabled={configState.status !== 'ready' || editMode.loading}
			>
				{$t('menu.edit')}
			</button>
			{#if editMode.failed}
				<p class="edit-error" role="alert">{$t('edit.loadFailed')}</p>
			{/if}
		{/if}
		{#if canEdit(sessionState.current) && !configState.redacted}
			<a class="settings" href={resolve('/settings/[section]', { section: 'general' })}>
				{$t('menu.settings')}
			</a>
		{/if}
		{#if sessionState.current.user}
			<UserMenu
				name={sessionState.current.user.name}
				local={sessionState.current.user.source === 'session'}
				sso={sessionState.current.sso}
				linked={sessionState.current.user.linked}
			/>
		{:else if sessionState.loaded && showSignIn(sessionState.current)}
			<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- loginHref() starts with resolve('/login') -->
			<a class="sign-in" href={loginHref()}>{$t('auth.signIn')}</a>
		{/if}
	</header>
	{#if searchOpen}
		<!-- A chunk that fails to load (offline) must not leave searchOpen stuck on. -->
		{#await import('#lib/search/QuickSearch.svelte').catch(() => {
			searchOpen = false;
			return undefined;
		}) then mod}
			{#if mod}
				<mod.default onclose={() => (searchOpen = false)} />
			{/if}
		{/await}
	{/if}
	{#if ssoReturn}
		{#await import('#lib/auth/SSONotice.svelte') then { default: SSONotice }}
			<SSONotice />
		{/await}
	{/if}

	<main>
		{@render children()}
	</main>

	<footer>
		<p role="status" data-testid="health">
			{#if health === undefined}
				{$t('health.checking')}
			{:else if health.ok}
				{$t('health.ok', { version: health.version })}
			{:else}
				{$t('health.error')}
			{/if}
		</p>
	</footer>
{/if}

<Toaster />

<style>
	:global(*, *::before, *::after) {
		box-sizing: border-box;
	}
	:global(body) {
		margin: 0;
		background: var(--page-bg);
		color: var(--fg);
		font-family: var(--font);
	}
	.safe {
		margin: 0;
		padding: 0.5rem 1rem;
		background: var(--accent);
		color: var(--accent-fg);
		font-size: 0.875rem;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.5rem;
		padding: 0.75rem 1rem;
		border-bottom: 1px solid var(--border);
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		color: inherit;
		font-weight: 700;
		text-decoration: none;
	}
	.search,
	.edit {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--btn-border);
		border-radius: var(--radius-md);
		background: var(--btn-bg);
		color: var(--btn-fg);
		font: inherit;
		cursor: pointer;
	}
	.settings,
	.sign-in {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		color: inherit;
		text-decoration: none;
	}
	.edit-error {
		margin: 0;
		color: var(--danger);
		font-size: 0.875rem;
	}
	.edit:disabled {
		opacity: 0.5;
		cursor: default;
	}
	/* Fills the space between the brand and the buttons, but is never
	   squeezed below its tabs' width: when they do not fit beside the
	   buttons, the whole list moves to its own row and wraps there. */
	header :global(nav) {
		flex: 1 0 auto;
		max-width: 100%;
	}
	main {
		padding: 1rem;
	}
	footer {
		padding: 0 1rem 1rem;
		color: var(--muted);
		font-size: 0.8125rem;
	}
</style>
