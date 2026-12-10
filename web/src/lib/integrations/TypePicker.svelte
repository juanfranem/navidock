<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { editMode } from '#lib/config/mode.svelte.js';
	import { locale, t, type MessageKey } from '#lib/i18n/index.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import type { CardEntry } from './catalog.svelte.js';
	import type { Manifest } from '#lib/api/integrations.js';
	import { cardPicture } from './cardPictures.js';
	import { groupEntries, pickerServices, type PickerService } from './pickerGroups.js';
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
	let search = $state<HTMLInputElement>();
	let query = $state('');

	const title = (e: CardEntry) => integrationText(e.manifest, e.spec.labelKey, $locale);
	const q = $derived(query.trim().toLowerCase());
	const visibleHost = $derived(
		HOST.filter((h) => q === '' || h.type.includes(q) || $t(h.title).toLowerCase().includes(q))
	);
	/** The services that already have a connection in the draft. */
	const connected = $derived(
		new Set((editMode.editor?.draft.connections ?? []).map((c) => c.integration))
	);
	// A service is named like the Connections panel names it; one without a connection
	// takes its only card's title, else its id.
	const serviceName = (m: Manifest) =>
		m.connection
			? integrationText(m, m.connection.labelKey, $locale)
			: m.cards.length === 1
				? integrationText(m, m.cards[0].labelKey, $locale)
				: m.id.charAt(0).toUpperCase() + m.id.slice(1);
	// The services show only while the search box is empty; typing lists cards (`hits`).
	const groups = $derived(pickerServices(entries, '', serviceName, title));
	// Typing lists the matching cards at once, whichever service they belong to.
	const hits = $derived(groupEntries(entries, query, title));
	const cardsText = (n: number) =>
		n === 1 ? $t('edit.pickCards.one') : $t('edit.pickCards.other', { n });

	/** Step 1 lists the services; step 2 the cards of the chosen one. */
	let view = $state<{ step: 'services' } | { step: 'cards'; service: PickerService }>({
		step: 'services'
	});
	let heading = $state<HTMLHeadingElement>();
	let list = $state<HTMLDivElement>();
	let scrolled = 0;

	async function open(service: PickerService) {
		// A service with a single card has nothing to choose: straight to its form.
		if (service.entries.length === 1) return onpick(service.entries[0].spec.type);
		scrolled = list?.scrollTop ?? 0;
		view = { step: 'cards', service };
		await tick();
		heading?.focus();
	}
	async function leave() {
		view = { step: 'services' };
		await tick();
		if (list) list.scrollTop = scrolled;
		search?.focus({ preventScroll: true });
	}

	$effect(() => {
		const opener = document.activeElement as HTMLElement | null;
		dialog.showModal();
		// Untracked: `search` is rebound on every step change, which must not reopen the modal.
		untrack(() => search?.focus());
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
	{#if view.step === 'services'}
		<label class="search">
			<span>{$t('edit.pickTypeSearch')}</span>
			<input type="search" bind:this={search} bind:value={query} />
		</label>
		<div class="list step" bind:this={list}>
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
			{#if q !== ''}
				{#each hits as g (g.category)}
					<section>
						<h3>{$t(`edit.category.${g.category}` as MessageKey)}</h3>
						<ul>
							{#each g.entries as e (e.spec.type)}
								<li>
									<button
										type="button"
										class="card hit"
										aria-labelledby="hit-{e.spec.type}"
										aria-describedby="hit-svc-{e.spec.type}"
										onclick={() => onpick(e.spec.type)}
									>
										<strong id="hit-{e.spec.type}">{title(e)}</strong>
										<span id="hit-svc-{e.spec.type}">{serviceName(e.manifest)}</span>
									</button>
								</li>
							{/each}
						</ul>
					</section>
				{/each}
			{:else}
				{#each groups as g (g.category)}
					<section>
						<h3>{$t(`edit.category.${g.category}` as MessageKey)}</h3>
						<ul>
							{#each g.services as s (s.manifest.id)}
								<li>
									<button
										type="button"
										class="svc"
										data-service-id={s.manifest.id}
										onclick={() => open(s)}
									>
										<ServiceLogo
											manifest={{ id: s.manifest.id, category: s.manifest.category, name: s.name }}
										/>
										<span class="text">
											<strong>{s.name}</strong>
											<span>{cardsText(s.entries.length)}</span>
										</span>
										{#if connected.has(s.manifest.id)}
											<span class="mark">{$t('edit.pickConnected')}</span>
										{/if}
									</button>
								</li>
							{/each}
						</ul>
					</section>
				{/each}
			{/if}
			<!-- Always present so screen readers announce the text when it appears. -->
			<p class="none" role="status">
				{#if visibleHost.length === 0 && hits.length === 0}{$t('edit.pickTypeNone')}{/if}
			</p>
		</div>
	{:else}
		<h3 class="service" tabindex="-1" bind:this={heading}>
			{$t('edit.pickServiceCards', { service: view.service.name })}
		</h3>
		<button type="button" class="back" onclick={leave}>← {$t('edit.pickBack')}</button>
		<div class="list step">
			<ul class="cards">
				{#each view.service.entries as e (e.spec.type)}
					{@const picture = cardPicture(e.spec.type)}
					<li>
						<button type="button" class="card" onclick={() => onpick(e.spec.type)}>
							<span class="picture">
								{#if picture}
									<img src={picture} alt="" loading="lazy" decoding="async" />
								{:else}
									<ServiceLogo
										manifest={{
											id: e.manifest.id,
											category: e.manifest.category,
											name: view.service.name
										}}
										size={48}
									/>
								{/if}
							</span>
							<strong>{title(e)}</strong>
						</button>
					</li>
				{/each}
			</ul>
		</div>
	{/if}
	<div class="buttons">
		<button type="button" class="cancel" onclick={onclose}>{$t('form.cancel')}</button>
	</div>
</dialog>

<style>
	dialog {
		width: min(36rem, calc(100vw - 2rem));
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
	.text {
		display: grid;
		min-width: 0;
		flex: 1;
		gap: 0.125rem;
	}
	.mark {
		padding: 0.125rem 0.5rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.75rem;
	}
	.back {
		justify-self: start;
		margin: 0 0 0.75rem;
	}
	h3.service {
		margin: 0 0 0.5rem;
		outline: none;
	}
	/* Each step slides in on the motion tokens, which are 0s with reduced motion (ADR 0086). */
	.step {
		animation: step-in var(--motion-base) var(--ease-out);
	}
	@keyframes step-in {
		from {
			opacity: 0;
			transform: translateY(0.5rem);
		}
	}
	ul.cards {
		grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
	}
	ul button.card {
		align-content: start;
		height: 100%;
	}
	/* Pictures of the cards are taken on the light theme: a fixed light tile in both schemes. */
	.picture {
		display: flex;
		align-items: center;
		justify-content: center;
		box-sizing: border-box;
		min-height: 5rem;
		padding: 0.25rem;
		border: 1px solid rgb(0 0 0 / 12%);
		border-radius: var(--radius-sm);
		background: #fff;
	}
	.picture img {
		display: block;
		max-width: 100%;
		max-height: 8rem;
		object-fit: contain;
	}
	.buttons {
		display: flex;
		justify-content: flex-end;
	}
</style>
