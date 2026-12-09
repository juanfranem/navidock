<script lang="ts">
	import { locale, t } from '#lib/i18n/index.js';
	import type { CardEntry } from './catalog.svelte.js';
	import { integrationText } from './text.js';

	/** "Add card" first asks what kind of card, when there is more than links. */
	let {
		entries,
		onpick,
		onclose
	}: {
		entries: CardEntry[];
		/** A host card type ('link', 'clock', 'note', 'bookmarks', 'search') or an integration card type. */
		onpick: (type: string) => void;
		onclose: () => void;
	} = $props();

	let dialog: HTMLDialogElement;

	$effect(() => {
		const opener = document.activeElement as HTMLElement | null;
		dialog.showModal();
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
	<ul>
		<li>
			<button type="button" onclick={() => onpick('link')}>
				<strong>{$t('edit.typeLink')}</strong>
				<span>{$t('edit.typeLinkHint')}</span>
			</button>
		</li>
		<li>
			<button type="button" onclick={() => onpick('clock')}>
				<strong>{$t('edit.typeClock')}</strong>
				<span>{$t('edit.typeClockHint')}</span>
			</button>
		</li>
		<li>
			<button type="button" onclick={() => onpick('note')}>
				<strong>{$t('edit.typeNote')}</strong>
				<span>{$t('edit.typeNoteHint')}</span>
			</button>
		</li>
		<li>
			<button type="button" onclick={() => onpick('bookmarks')}>
				<strong>{$t('edit.typeBookmarks')}</strong>
				<span>{$t('edit.typeBookmarksHint')}</span>
			</button>
		</li>
		<li>
			<button type="button" onclick={() => onpick('search')}>
				<strong>{$t('edit.typeSearch')}</strong>
				<span>{$t('edit.typeSearchHint')}</span>
			</button>
		</li>
		{#each entries as e (e.spec.type)}
			<li>
				<button type="button" onclick={() => onpick(e.spec.type)}>
					<strong>{integrationText(e.manifest, e.spec.labelKey, $locale)}</strong>
				</button>
			</li>
		{/each}
	</ul>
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
	ul {
		display: grid;
		gap: 0.5rem;
		max-height: 60vh;
		margin: 0 0 1rem;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	ul button {
		display: grid;
		gap: 0.125rem;
		width: 100%;
		padding: 0.625rem 0.75rem;
		text-align: left;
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
