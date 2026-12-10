<script lang="ts">
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import type { CardEntry } from './catalog.svelte.js';
	import { groupEntries } from './pickerGroups.js';
	import { integrationText } from './text.js';

	/** "Add card" first asks what kind of card, when there is more than links. */
	let {
		entries,
		onpick,
		onclose
	}: {
		entries: CardEntry[];
		/** A host card type ('link', 'clock', 'countdown', 'embed', 'note', 'bookmarks', 'search') or an integration card type. */
		onpick: (type: string) => void;
		onclose: () => void;
	} = $props();

	const HOST: { type: string; title: MessageKey; hint: MessageKey }[] = [
		{ type: 'link', title: 'edit.typeLink', hint: 'edit.typeLinkHint' },
		{ type: 'clock', title: 'edit.typeClock', hint: 'edit.typeClockHint' },
		{ type: 'countdown', title: 'edit.typeCountdown', hint: 'edit.typeCountdownHint' },
		{ type: 'embed', title: 'edit.typeEmbed', hint: 'edit.typeEmbedHint' },
		{ type: 'note', title: 'edit.typeNote', hint: 'edit.typeNoteHint' },
		{ type: 'bookmarks', title: 'edit.typeBookmarks', hint: 'edit.typeBookmarksHint' },
		{ type: 'search', title: 'edit.typeSearch', hint: 'edit.typeSearchHint' }
	];

	let dialog: HTMLDialogElement;
	let search: HTMLInputElement;
	let query = $state('');

	const title = (e: CardEntry) => integrationText(e.manifest, e.spec.labelKey, $locale);
	const q = $derived(query.trim().toLowerCase());
	const visibleHost = $derived(
		HOST.filter((h) => q === '' || h.type.includes(q) || $t(h.title).toLowerCase().includes(q))
	);
	const groups = $derived(groupEntries(entries, query, title));

	$effect(() => {
		const opener = document.activeElement as HTMLElement | null;
		dialog.showModal();
		search.focus();
		return () => {
			dialog.close();
			if (opener?.isConnected) opener.focus();
		};
	});
</script>

<dialog
	bind:this={dialog}
	aria-labelledby="type-picker-title"
	oncancel={(e) => e.target === e.currentTarget && onclose()}
>
	<h2 id="type-picker-title">{$t('edit.pickType')}</h2>
	<label class="search">
		<span>{$t('edit.pickTypeSearch')}</span>
		<input type="search" bind:this={search} bind:value={query} />
	</label>
	<div class="list">
		{#if visibleHost.length > 0}
			<ul>
				{#each visibleHost as h (h.type)}
					<li>
						<button type="button" onclick={() => onpick(h.type)}>
							<strong>{$t(h.title)}</strong>
							<span>{$t(h.hint)}</span>
						</button>
					</li>
				{/each}
			</ul>
		{/if}
		{#each groups as g (g.category)}
			<section>
				<h3>{$t(`edit.category.${g.category}` as MessageKey)}</h3>
				<ul>
					{#each g.entries as e (e.spec.type)}
						<li>
							<button type="button" class="svc" onclick={() => onpick(e.spec.type)}>
								<ServiceLogo
									manifest={{ id: e.manifest.id, category: e.manifest.category, name: title(e) }}
								/>
								<strong>{title(e)}</strong>
							</button>
						</li>
					{/each}
				</ul>
			</section>
		{/each}
		<!-- Always present so screen readers announce the text when it appears. -->
		<p class="none" role="status">
			{#if visibleHost.length === 0 && groups.length === 0}{$t('edit.pickTypeNone')}{/if}
		</p>
	</div>
	<div class="buttons">
		<button type="button" class="cancel" onclick={onclose}>{$t('form.cancel')}</button>
	</div>
</dialog>

<style>
	dialog {
		width: min(28rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
	}
	h2 {
		margin: 0 0 1rem;
		font-size: 1.125rem;
	}
	/* Same look as the inputs of FormDialog, which this dialog (no form) does not inherit. */
	.search {
		display: grid;
		gap: 0.25rem;
		margin: 0 0 0.75rem;
		font-size: 0.875rem;
	}
	.search input {
		box-sizing: border-box;
		width: 100%;
		padding: 0.375rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
	}
	.search input:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 1px;
	}
	.list {
		display: grid;
		gap: 0.75rem;
		max-height: 60vh;
		margin: 0 0 1rem;
		overflow-y: auto;
	}
	h3 {
		margin: 0 0 0.375rem;
		color: var(--muted);
		font-size: 0.8125rem;
		font-weight: 600;
	}
	.none {
		margin: 0;
		color: var(--muted);
	}
	ul {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	ul button {
		display: grid;
		gap: 0.125rem;
		width: 100%;
		padding: 0.625rem 0.75rem;
		text-align: left;
	}
	ul button.svc {
		display: flex;
		align-items: center;
		gap: 0.625rem;
	}
	ul span {
		color: var(--muted);
		font-size: 0.8125rem;
	}
	button {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	ul button:hover,
	ul button:focus-visible {
		background: var(--card-bg-hover);
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
	}
</style>
