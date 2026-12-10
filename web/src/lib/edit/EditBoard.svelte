<script lang="ts">
	import { tick } from 'svelte';
	import { flip } from 'svelte/animate';
	import Glyph from '#lib/icons/Glyph.svelte';
	import { motionMs } from '#lib/motion/motion.js';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import LinkFace from '#lib/components/cards/LinkFace.svelte';
	import type { ConnectionError } from '#lib/api/connections.js';
	import { problemKey } from '#lib/config/errors.js';
	import { newId } from '#lib/config/ids.js';
	import { isHostType } from '#lib/config/hostTypes.js';
	import { boardColumns } from '#lib/config/layout.js';
	import { editMode, stopEditing } from '#lib/config/mode.svelte.js';
	import { moveCard, moveSection, type CardPos } from '#lib/config/moves.js';
	import { configState } from '#lib/config/state.svelte.js';
	import { setSetting } from '#lib/config/settings.js';
	import { sessionState } from '#lib/auth/session.svelte.js';
	import type { Card, LinkOptions, Section } from '#lib/config/types.js';
	import type { Theme } from '#lib/theme/tokens.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import { defaultOptions } from '#lib/integrations/fields.js';
	import IntegrationDialog from '#lib/integrations/IntegrationDialog.svelte';
	import MissingPluginDialog from '#lib/integrations/MissingPluginDialog.svelte';
	import { integrationText } from '#lib/integrations/text.js';
	import TypePicker from '#lib/integrations/TypePicker.svelte';
	import BoardDialog from './BoardDialog.svelte';
	import CardDialog from './CardDialog.svelte';
	import BookmarksDialog from './BookmarksDialog.svelte';
	import SearchDialog from './SearchDialog.svelte';
	import ClockDialog from './ClockDialog.svelte';
	import CountdownDialog from './CountdownDialog.svelte';
	import EmbedDialog from './EmbedDialog.svelte';
	import NoteDialog from './NoteDialog.svelte';
	import { locate } from './paths.js';
	import SectionDialog from './SectionDialog.svelte';
	import LoginDialog from './LoginDialog.svelte';
	import SettingsDialog from './SettingsDialog.svelte';
	import ThemeDialog from './ThemeDialog.svelte';
	import CustomCssDialog from './CustomCssDialog.svelte';
	import { sortable, type DropTarget } from './sortable.js';
	import type {
		BoardValue,
		CardValue,
		BookmarksValue,
		SearchValue,
		ClockValue,
		CountdownValue,
		EmbedValue,
		IntegrationValue,
		NoteValue,
		LinkValue,
		SectionValue
	} from './types.js';

	/** undefined = the first board (route "/"). */
	let { slug }: { slug: string | undefined } = $props();

	// Mounted only while editing (see Dashboard.svelte).
	const editor = editMode.editor!;
	const draft = $derived(editor.draft);
	const boardIndex = $derived(
		slug === undefined
			? draft.boards.length
				? 0
				: -1
			: draft.boards.findIndex((b) => b.slug === slug)
	);
	const board = $derived(boardIndex >= 0 ? draft.boards[boardIndex] : undefined);
	const untitled = $derived($t('edit.untitledSection'));

	// --- layout (same rules as the view, Board.svelte) ---
	let columns = $state(boardColumns(window.innerWidth));
	let container = $state<HTMLElement>();
	$effect(() => {
		if (!container) return;
		const observer = new ResizeObserver(([entry]) => {
			columns = boardColumns(entry.contentRect.width);
		});
		observer.observe(container);
		return () => observer.disconnect();
	});

	// --- leaving ---
	$effect(() => {
		const guard = (e: BeforeUnloadEvent) => {
			if (editor.dirty) e.preventDefault();
		};
		addEventListener('beforeunload', guard);
		return () => removeEventListener('beforeunload', guard);
	});

	/** Leaves edit mode and, if the URL's board no longer exists, goes home. */
	function leave() {
		const id = board?.id;
		stopEditing();
		if (slug === undefined) return;
		const saved = configState.doc?.boards.find((b) => b.id === id);
		if (saved?.slug !== slug)
			void goto(saved ? resolve('/b/[slug]', { slug: saved.slug }) : resolve('/'), {
				replaceState: true
			});
	}

	function cancel() {
		if (editor.dirty && !confirm($t('edit.discardConfirm'))) return;
		leave();
	}

	async function save() {
		if (await editor.save()) stopEditing();
	}

	async function reload() {
		await configState.load();
		leave();
	}

	async function overwrite() {
		if (await editor.overwrite()) stopEditing();
	}

	// --- 422 problems, mapped to what they point at ---
	const located = $derived(
		editor.failure?.kind === 'invalid'
			? editor.failure.problems.map((p) => ({
					...locate((editor.failure as { sent: typeof draft }).sent, p.path, untitled),
					code: p.code
				}))
			: []
	);
	/** Translated name of the field a problem path ends in, if it is a form field. */
	const FIELDS = {
		label: 'form.label',
		url: 'form.url',
		icon: 'form.icon',
		title: 'form.title',
		slug: 'form.slug',
		span: 'form.span',
		w: 'form.w',
		h: 'form.h'
	} as const;
	/** Why a connection's key was not saved, translated. */
	function secretReason(e: ConnectionError): string {
		switch (e.kind) {
			case 'unauthenticated':
				return $t('errors.unauthenticated');
			case 'unknown_connection':
				return $t('problem.unknown_connection');
			case 'invalid':
				return $t(problemKey(e.details[0]?.code ?? e.code));
			default:
				return $t('edit.saveFailed', { status: e.status });
		}
	}
	function fieldName(field: string): string {
		const last = field.split('.').pop() ?? '';
		return Object.hasOwn(FIELDS, last) ? $t(FIELDS[last as keyof typeof FIELDS]) : '';
	}
	const invalidIds = $derived(new Set(located.flatMap((l) => [l.card, l.section].filter(Boolean))));

	// --- forms ---
	type Form =
		| { kind: 'board'; isNew: boolean; value: BoardValue }
		| { kind: 'section'; id?: string; value: SectionValue }
		| { kind: 'card'; section: string; id?: string; value: CardValue }
		| { kind: 'picker'; section: string }
		| { kind: 'settings' }
		| { kind: 'theme' }
		| { kind: 'customCss' }
		| { kind: 'login' }
		| { kind: 'plugins' }
		/** open: a connection whose form opens at once. */
		| { kind: 'connections'; open?: string };
	// Opened from a card's "Key missing" button.
	let form = $state<Form | null>(
		editMode.openConnections === null
			? null
			: { kind: 'connections', open: editMode.openConnections || undefined }
	);
	editMode.openConnections = null;

	const otherSlugs = (exceptId?: string) =>
		draft.boards.filter((b) => b.id !== exceptId).map((b) => b.slug);

	function goToBoard(newSlug: string, replaceState = false) {
		void goto(resolve('/b/[slug]', { slug: newSlug }), { replaceState });
	}

	function applyBoard(v: BoardValue, isNew: boolean) {
		if (isNew) {
			const id = newId(draft);
			editor.apply((d) => {
				d.boards.push({ id, slug: v.slug, title: v.title, sections: [] });
			});
			goToBoard(v.slug);
			return;
		}
		const id = board!.id;
		editor.apply((d) => {
			const b = d.boards.find((x) => x.id === id)!;
			b.title = v.title;
			b.slug = v.slug;
		});
		// Keep the URL on this board when its slug changes.
		if (slug !== undefined && v.slug !== slug) goToBoard(v.slug, true);
	}

	function deleteBoard() {
		if (!board || !confirm($t('edit.deleteBoardConfirm', { title: board.title }))) return;
		const id = board.id;
		editor.apply((d) => {
			d.boards = d.boards.filter((b) => b.id !== id);
		});
		form = null;
		void goto(resolve('/'), { replaceState: true });
	}

	function moveBoard(delta: -1 | 1) {
		const from = boardIndex;
		const to = from + delta;
		if (from < 0 || to < 0 || to >= draft.boards.length) return;
		const current = draft.boards[from].slug;
		editor.apply((d) => {
			const [b] = d.boards.splice(from, 1);
			d.boards.splice(to, 0, b);
		});
		// On "/" (the first board) stay on the board that moved.
		if (slug === undefined) goToBoard(current, true);
	}

	function applySection(v: SectionValue, id?: string) {
		const boardId = board!.id;
		const newSectionId = id ?? newId(draft);
		editor.apply((d) => {
			const b = d.boards.find((x) => x.id === boardId)!;
			let s = b.sections.find((x) => x.id === id);
			if (!s) {
				s = { id: newSectionId, title: '', span: 1, cards: [] };
				b.sections.push(s);
			}
			s.title = v.title;
			s.span = v.span;
			// Defaults stay out of the file (ADR 0010).
			if (v.layout === 'grid') delete s.layout;
			else s.layout = v.layout;
			if (v.icon) s.icon = v.icon;
			else delete s.icon;
		});
	}

	function sectionValue(section?: Section): SectionValue {
		return section
			? {
					title: section.title,
					span: section.span,
					layout: section.layout ?? 'grid',
					icon: section.icon
				}
			: { title: '', span: 1, layout: 'grid' };
	}

	function deleteSection(section: Section) {
		const title = section.title || untitled;
		if (
			section.cards.length > 0 &&
			!confirm($t('edit.deleteSectionConfirm', { title, count: section.cards.length }))
		)
			return;
		editor.apply((d) => {
			for (const b of d.boards) b.sections = b.sections.filter((s) => s.id !== section.id);
		});
		form = null;
	}

	function applyCard(v: CardValue, sectionId: string, id?: string) {
		const newCardId = id ?? newId(draft);
		editor.apply((d) => {
			const s = d.boards.flatMap((b) => b.sections).find((x) => x.id === sectionId)!;
			let c = s.cards.find((x) => x.id === id);
			if (!c) {
				c = { id: newCardId, type: v.type, w: 1, h: 1, options: {} };
				s.cards.push(c);
			}
			Object.assign(c, { w: v.w, h: v.h, options: v.options });
			if (v.variant === 'compact') delete c.variant;
			else c.variant = v.variant;
		});
	}

	function deleteCard(id: string, label: string) {
		if (!confirm($t('edit.deleteCardConfirm', { label }))) return;
		editor.apply((d) => {
			for (const s of d.boards.flatMap((b) => b.sections))
				s.cards = s.cards.filter((c) => c.id !== id);
		});
		form = null;
	}

	/** Opens the form of a card, or "Add card": always the type picker (host cards, then integrations). */
	function openCard(sectionId: string, card?: Card) {
		if (!card) {
			form = { kind: 'picker', section: sectionId };
			return;
		}
		if (!editable(card.type)) return;
		form = {
			kind: 'card',
			section: sectionId,
			id: card.id,
			value: {
				type: card.type,
				options: card.options as LinkOptions & Record<string, unknown>,
				w: card.w,
				h: card.h,
				variant: card.variant ?? 'compact'
			}
		};
	}

	/** Host cards, known types, and (once the catalog has loaded) types known to be missing. */
	const editable = (type: string) =>
		isHostType(type) || !!catalogState.lookup(type) || catalogState.missing(type);

	function newCard(sectionId: string, type: string) {
		const spec = catalogState.lookup(type)?.spec;
		const size = (n: number | undefined) => Math.min(Math.max(n ?? 1, 1), 4);
		const host: Record<string, CardValue> = {
			clock: { type: 'clock', options: {}, w: 2, h: 1, variant: 'compact' },
			countdown: { type: 'countdown', options: { target: '' }, w: 2, h: 1, variant: 'compact' },
			embed: { type: 'embed', options: { url: '' }, w: 2, h: 2, variant: 'compact' },
			note: { type: 'note', options: { text: '' }, w: 2, h: 2, variant: 'compact' },
			search: { type: 'search', options: {}, w: 2, h: 1, variant: 'compact' },
			bookmarks: {
				type: 'bookmarks',
				options: { links: [{ label: '', url: '' }] },
				w: 2,
				h: 1,
				variant: 'compact'
			}
		};
		form = {
			kind: 'card',
			section: sectionId,
			value: Object.hasOwn(host, type)
				? host[type]
				: spec
					? {
							type,
							options: defaultOptions(spec.fields),
							w: size(spec.w),
							h: size(spec.h),
							variant: 'compact'
						}
					: { type: 'link', options: { label: '', url: '' }, w: 1, h: 1, variant: 'compact' }
		};
	}

	/** The translated name of an integration card's type, or the type itself. */
	function typeLabel(type: string): string {
		if (type === 'clock') return $t('edit.typeClock');
		if (type === 'countdown') return $t('edit.typeCountdown');
		if (type === 'embed') return $t('edit.typeEmbed');
		if (type === 'note') return $t('edit.typeNote');
		if (type === 'bookmarks') return $t('edit.typeBookmarks');
		if (type === 'search') return $t('edit.typeSearch');
		const e = catalogState.lookup(type);
		return e ? integrationText(e.manifest, e.spec.labelKey, $locale) : type;
	}

	// --- moving: pointer (sortable action) and keyboard share these ---
	let dragId = $state<string | null>(null);
	let live = $state('');
	let grab = $state<
		| { kind: 'card'; id: string; origin: CardPos }
		| { kind: 'section'; id: string; origin: number }
		| null
	>(null);

	/** What names a card in edit mode: its own label or title, else its type. */
	function cardLabel(c: Card): string {
		const o = c.options as { label?: string; title?: string };
		if (c.type === 'link') return o.label || c.id;
		if (c.type === 'clock') return o.label || typeLabel(c.type);
		if (c.type === 'search') return typeLabel(c.type);
		if (c.type === 'note' || c.type === 'bookmarks' || c.type === 'countdown' || c.type === 'embed')
			return o.title || typeLabel(c.type);
		return catalogState.lookup(c.type) ? typeLabel(c.type) : c.id;
	}

	function findCard(id: string): (CardPos & { card: Card }) | null {
		for (const s of board?.sections ?? []) {
			const index = s.cards.findIndex((c) => c.id === id);
			if (index >= 0) return { section: s.id, index, card: s.cards[index] };
		}
		return null;
	}

	function placeCard(id: string, to: CardPos) {
		const from = findCard(id);
		if (!from || (from.section === to.section && from.index === to.index)) return;
		editor.apply((d) => moveCard(d, { section: from.section, index: from.index }, to));
	}

	function placeSection(id: string, to: number) {
		const from = board?.sections.findIndex((s) => s.id === id) ?? -1;
		if (from < 0 || from === to) return;
		editor.apply((d) => moveSection(d, board!.id, from, to));
	}

	/** Pointer target → move. Indexes count the dragged item where it is now. */
	function overCard(id: string, target: DropTarget) {
		if (target.kind !== 'card') return;
		const from = findCard(id);
		if (!from) return;
		let index = target.index;
		if (target.section === from.section && index > from.index) index -= 1;
		placeCard(id, { section: target.section, index });
	}

	function overSection(id: string, target: DropTarget) {
		if (target.kind !== 'section' || !board) return;
		const from = board.sections.findIndex((s) => s.id === id);
		let index = target.index;
		if (index > from) index -= 1;
		placeSection(id, index);
	}

	async function refocus(id: string) {
		await tick();
		document.querySelector<HTMLElement>(`[data-handle="${id}"]`)?.focus();
	}

	function announceCard(id: string) {
		const pos = findCard(id);
		if (!pos) return;
		live = $t('dnd.movedCard', {
			label: cardLabel(pos.card),
			position: pos.index + 1,
			total: board!.sections.find((s) => s.id === pos.section)!.cards.length,
			section: board!.sections.find((s) => s.id === pos.section)!.title || untitled
		});
	}

	function sectionName(id: string) {
		return board?.sections.find((s) => s.id === id)?.title || untitled;
	}

	function announceSection(id: string) {
		const sections = board!.sections;
		live = $t('dnd.movedSection', {
			label: sectionName(id),
			position: sections.findIndex((s) => s.id === id) + 1,
			total: sections.length
		});
	}

	const direction = (key: string) =>
		key === 'ArrowRight' || key === 'ArrowDown'
			? 1
			: key === 'ArrowLeft' || key === 'ArrowUp'
				? -1
				: 0;

	function keyCard(e: KeyboardEvent, id: string) {
		const pos = findCard(id);
		if (!pos || !board) return;
		const label = cardLabel(pos.card);
		if (e.key === ' ') {
			e.preventDefault();
			if (grab?.id === id) {
				grab = null;
				live = $t('dnd.dropped', { label });
			} else {
				grab = { kind: 'card', id, origin: { section: pos.section, index: pos.index } };
				live = $t('dnd.picked', { label });
			}
			return;
		}
		if (grab?.kind !== 'card' || grab.id !== id) return;
		if (e.key === 'Escape') {
			e.preventDefault();
			placeCard(id, grab.origin);
			grab = null;
			live = $t('dnd.cancelled', { label });
			void refocus(id);
			return;
		}
		const dir = direction(e.key);
		if (!dir) return;
		e.preventDefault();
		const sections = board.sections;
		const si = sections.findIndex((s) => s.id === pos.section);
		let to: CardPos | null = null;
		if (dir > 0) {
			if (pos.index < sections[si].cards.length - 1)
				to = { section: pos.section, index: pos.index + 1 };
			else if (si < sections.length - 1) to = { section: sections[si + 1].id, index: 0 };
		} else {
			if (pos.index > 0) to = { section: pos.section, index: pos.index - 1 };
			else if (si > 0) to = { section: sections[si - 1].id, index: sections[si - 1].cards.length };
		}
		if (!to) return;
		placeCard(id, to);
		announceCard(id);
		void refocus(id);
	}

	function keySection(e: KeyboardEvent, id: string) {
		if (!board) return;
		const label = sectionName(id);
		const index = board.sections.findIndex((s) => s.id === id);
		if (e.key === ' ') {
			e.preventDefault();
			if (grab?.id === id) {
				grab = null;
				live = $t('dnd.dropped', { label });
			} else {
				grab = { kind: 'section', id, origin: index };
				live = $t('dnd.picked', { label });
			}
			return;
		}
		if (grab?.kind !== 'section' || grab.id !== id) return;
		if (e.key === 'Escape') {
			e.preventDefault();
			placeSection(id, grab.origin);
			grab = null;
			live = $t('dnd.cancelled', { label });
			void refocus(id);
			return;
		}
		const dir = direction(e.key);
		const to = index + dir;
		if (!dir || to < 0 || to >= board.sections.length) return;
		e.preventDefault();
		placeSection(id, to);
		announceSection(id);
		void refocus(id);
	}

	const showModal = (d: HTMLDialogElement) => d.showModal();

	/** Space activates buttons on keyup; it is ours on drag handles. */
	const noSpaceClick = (e: KeyboardEvent) => {
		if (e.key === ' ') e.preventDefault();
	};
</script>

<div class="toolbar" role="toolbar" aria-label={$t('edit.toolbar')}>
	<strong>{$t('edit.toolbar')}</strong>
	<button
		type="button"
		onclick={() => (form = { kind: 'board', isNew: true, value: { title: '', slug: '' } })}
	>
		+ {$t('edit.addBoard')}
	</button>
	{#if board}
		<button
			type="button"
			onclick={() =>
				(form = { kind: 'board', isNew: false, value: { title: board.title, slug: board.slug } })}
		>
			{$t('edit.boardSettings')}
		</button>
		<button
			type="button"
			aria-label={$t('edit.moveBoardLeft')}
			title={$t('edit.moveBoardLeft')}
			disabled={boardIndex === 0}
			onclick={() => moveBoard(-1)}
		>
			←
		</button>
		<button
			type="button"
			aria-label={$t('edit.moveBoardRight')}
			title={$t('edit.moveBoardRight')}
			disabled={boardIndex === draft.boards.length - 1}
			onclick={() => moveBoard(1)}
		>
			→
		</button>
	{/if}
	<button type="button" onclick={() => (form = { kind: 'settings' })}>
		{$t('edit.dashboardSettings')}
	</button>
	<button type="button" onclick={() => (form = { kind: 'theme' })}>
		{$t('edit.theme')}
	</button>
	<button type="button" onclick={() => (form = { kind: 'customCss' })}>
		{$t('edit.customCss')}
	</button>
	<button type="button" onclick={() => (form = { kind: 'login' })}>
		{$t('edit.usersLogin')}
	</button>
	{#if catalogState.manifests.some((m) => m.connection)}
		<button type="button" onclick={() => (form = { kind: 'connections' })}>
			{$t('connections.title')}
		</button>
	{/if}
	<!-- Plugin routes need a signed-in user (Q3 = B); the server enforces it. -->
	{#if sessionState.current.user}
		<button type="button" onclick={() => (form = { kind: 'plugins' })}>
			{$t('edit.plugins')}
		</button>
	{/if}
	<span class="spacer"></span>
	<button type="button" onclick={cancel}>{$t('edit.cancel')}</button>
	<button type="button" class="primary" onclick={save} disabled={!editor.dirty || editor.saving}>
		{$t(editor.saving ? 'edit.saving' : 'edit.save')}
	</button>
</div>

{#if editor.failure?.kind === 'invalid'}
	<div class="problems" role="alert" data-testid="save-problems">
		<p>{$t('edit.problems')}</p>
		<ul>
			{#each located as l, i (i)}
				<li>
					{[l.where.join(' › '), fieldName(l.field)].filter(Boolean).join(' · ')}{l.where.length ||
					fieldName(l.field)
						? ': '
						: ''}{$t(problemKey(l.code))}
				</li>
			{/each}
		</ul>
	</div>
{:else if editor.failure?.kind === 'unauthenticated'}
	<p class="problems" role="alert">{$t('errors.unauthenticated')}</p>
{:else if editor.failure?.kind === 'http'}
	<p class="problems" role="alert">{$t('edit.saveFailed', { status: editor.failure.status })}</p>
{:else if editor.failure?.kind === 'secret'}
	{@const f = editor.failure}
	<p class="problems" role="alert">
		{$t('connections.secretFailed', {
			name: draft.connections?.find((c) => c.id === f.connection)?.name ?? f.connection,
			reason: secretReason(f.error)
		})}
		<button type="button" onclick={() => (form = { kind: 'connections', open: f.connection })}>
			{$t('connections.title')}
		</button>
	</p>
{/if}

<p class="visually-hidden" aria-live="assertive" data-testid="live">{live}</p>

{#if !board}
	<p>{draft.boards.length === 0 ? $t('edit.noBoards') : $t('board.notFound')}</p>
{:else}
	<h1 class="visually-hidden">{board.title}</h1>
	<div class="board" bind:this={container} style:--cols={columns} data-columns={columns}>
		{#each board.sections as section, si (section.id)}
			{@const span = Math.min(section.span, columns)}
			{@const cols = 4 * span}
			<section
				class="section"
				class:dragging={dragId === section.id}
				class:grabbed={grab?.id === section.id}
				class:invalid={invalidIds.has(section.id)}
				style:--span={span}
				data-layout={section.layout ?? 'grid'}
				data-drop="section"
				data-index={si}
				data-sortable-item
				data-testid="section"
				animate:flip={{ duration: motionMs('base') }}
			>
				<header>
					<button
						type="button"
						class="handle"
						data-handle={section.id}
						aria-label={$t('edit.moveHandle', { label: section.title || untitled })}
						aria-pressed={grab?.id === section.id}
						use:sortable={{
							kind: 'section',
							onover: (target) => overSection(section.id, target),
							onstart: () => (dragId = section.id),
							onend: () => (dragId = null)
						}}
						onclick={() =>
							(form = { kind: 'section', id: section.id, value: sectionValue(section) })}
						onkeydown={(e) => keySection(e, section.id)}
						onkeyup={noSpaceClick}
					>
						⠿
					</button>
					<h2>
						{#if section.title && section.icon}<Glyph id={section.icon} size={20} />{/if}
						<span>{section.title || untitled}</span>
					</h2>
					<button
						type="button"
						class="small"
						onclick={() =>
							(form = { kind: 'section', id: section.id, value: sectionValue(section) })}
					>
						{$t('edit.editSection')}
					</button>
				</header>
				<div class="cards" style:--cols={cols} data-drop="cards" data-section={section.id}>
					{#each section.cards as card, ci (card.id)}
						{@const label = cardLabel(card)}
						<div
							class="cell"
							class:dragging={dragId === card.id}
							class:grabbed={grab?.id === card.id}
							class:invalid={invalidIds.has(card.id)}
							animate:flip={{ duration: motionMs('base') }}
							style:--w={Math.min(card.w, cols)}
							style:--h={card.h}
							data-drop="card"
							data-section={section.id}
							data-index={ci}
							data-type={card.type}
							data-variant={card.variant ?? 'compact'}
							data-sortable-item
							data-testid="card"
						>
							<button
								type="button"
								class="handle"
								data-handle={card.id}
								aria-label={$t('edit.moveHandle', { label })}
								aria-pressed={grab?.id === card.id}
								use:sortable={{
									kind: 'card',
									onover: (target) => overCard(card.id, target),
									onstart: () => (dragId = card.id),
									onend: () => (dragId = null)
								}}
								onclick={() => openCard(section.id, card)}
								onkeydown={(e) => keyCard(e, card.id)}
								onkeyup={noSpaceClick}
							>
								⠿
							</button>
							<button
								type="button"
								class="face card-face"
								disabled={!editable(card.type)}
								onclick={() => openCard(section.id, card)}
							>
								{#if card.type === 'link'}
									<LinkFace options={card.options as LinkOptions} />
								{:else if card.type === 'clock' || card.type === 'countdown' || card.type === 'embed' || card.type === 'note' || card.type === 'bookmarks' || card.type === 'search'}
									<span class="type-face" title={label} data-testid="host-face">{label}</span>
								{:else}
									{@const m = catalogState.lookup(card.type)?.manifest}
									<ServiceLogo
										manifest={{
											id: m?.id ?? card.type,
											category: m?.category,
											name: typeLabel(card.type)
										}}
									/>
									<span
										class="type-face"
										title={typeLabel(card.type)}
										data-testid="integration-face"
									>
										{typeLabel(card.type)}
									</span>
								{/if}
							</button>
						</div>
					{/each}
				</div>
				<button type="button" class="add" onclick={() => openCard(section.id)}>
					+ {$t('edit.addCard')}
				</button>
			</section>
		{/each}
		<button
			type="button"
			class="add add-section"
			onclick={() => (form = { kind: 'section', value: sectionValue() })}
		>
			+ {$t('edit.addSection')}
		</button>
	</div>
{/if}

{#if form?.kind === 'board'}
	{@const f = form}
	<BoardDialog
		value={f.value}
		isNew={f.isNew}
		otherSlugs={otherSlugs(f.isNew ? undefined : board?.id)}
		onapply={(v: BoardValue) => applyBoard(v, f.isNew)}
		onclose={() => (form = null)}
		ondelete={f.isNew ? undefined : deleteBoard}
	/>
{:else if form?.kind === 'section'}
	{@const f = form}
	{@const existing = board?.sections.find((s) => s.id === f.id)}
	<SectionDialog
		value={f.value}
		isNew={!f.id}
		onapply={(v: SectionValue) => applySection(v, f.id)}
		onclose={() => (form = null)}
		ondelete={existing ? () => deleteSection(existing) : undefined}
	/>
{:else if form?.kind === 'picker'}
	{@const f = form}
	<TypePicker
		entries={catalogState.entries}
		onpick={(type: string) => newCard(f.section, type)}
		onclose={() => (form = null)}
	/>
{:else if form?.kind === 'card'}
	{@const f = form}
	{@const inList = board?.sections.find((s) => s.id === f.section)?.layout === 'list'}
	{@const entry = isHostType(f.value.type) ? undefined : catalogState.lookup(f.value.type)}
	{#if f.value.type === 'clock'}
		<ClockDialog
			value={f.value as ClockValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if f.value.type === 'countdown'}
		<CountdownDialog
			value={f.value as CountdownValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if f.value.type === 'embed'}
		<EmbedDialog
			value={f.value as EmbedValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if f.value.type === 'bookmarks'}
		<BookmarksDialog
			value={f.value as BookmarksValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if f.value.type === 'search'}
		<SearchDialog
			value={f.value as SearchValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if f.value.type === 'note'}
		<NoteDialog
			value={f.value as NoteValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id
				? () => deleteCard(f.id!, cardLabel({ ...f.value, id: f.id!, options: f.value.options }))
				: undefined}
		/>
	{:else if entry}
		<IntegrationDialog
			{entry}
			value={f.value as IntegrationValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id ? () => deleteCard(f.id!, typeLabel(f.value.type)) : undefined}
		/>
	{:else if catalogState.missing(f.value.type)}
		<MissingPluginDialog
			type={f.value.type}
			options={f.value.options}
			onclose={() => (form = null)}
			ondelete={f.id ? () => deleteCard(f.id!, f.value.type) : undefined}
		/>
	{:else}
		<CardDialog
			value={f.value as LinkValue}
			isNew={!f.id}
			{inList}
			onapply={(v: CardValue) => applyCard(v, f.section, f.id)}
			onclose={() => (form = null)}
			ondelete={f.id ? () => deleteCard(f.id!, (f.value as LinkValue).options.label) : undefined}
		/>
	{/if}
{:else if form?.kind === 'login'}
	<LoginDialog onclose={() => (form = null)} />
{:else if form?.kind === 'connections'}
	{@const f = form}
	{#await import('#lib/integrations/ConnectionsDialog.svelte') then { default: ConnectionsDialog }}
		<ConnectionsDialog {editor} open={f.open} onclose={() => (form = null)} />
	{/await}
{:else if form?.kind === 'plugins'}
	{#await import('#lib/components/PluginsDialog.svelte') then { default: PluginsDialog }}
		<PluginsDialog onclose={() => (form = null)} />
	{/await}
{:else if form?.kind === 'settings'}
	<SettingsDialog
		blockRemoteIcons={draft.settings?.blockRemoteIcons === true}
		onapply={(block: boolean) =>
			editor.apply((d) => setSetting(d, 'blockRemoteIcons', block || undefined))}
		onclose={() => (form = null)}
	/>
{:else if form?.kind === 'theme'}
	<ThemeDialog
		value={draft.settings?.theme ?? {}}
		onapply={(theme: Theme | undefined) => editor.apply((d) => setSetting(d, 'theme', theme))}
		onclose={() => (form = null)}
	/>
{:else if form?.kind === 'customCss'}
	<CustomCssDialog
		value={draft.settings?.customCss ?? ''}
		onapply={(css: string | undefined) => editor.apply((d) => setSetting(d, 'customCss', css))}
		onclose={() => (form = null)}
	/>
{/if}

{#if editor.failure?.kind === 'stale'}
	<dialog
		use:showModal
		oncancel={(e) => e.preventDefault()}
		class="conflict"
		role="alertdialog"
		aria-labelledby="conflict-title"
		aria-describedby="conflict-body"
	>
		<h2 id="conflict-title">{$t('edit.conflictTitle')}</h2>
		<p id="conflict-body">{$t('edit.conflictBody')}</p>
		<div class="buttons">
			<button type="button" onclick={reload}>{$t('edit.reload')}</button>
			<button type="button" class="primary" onclick={overwrite}>{$t('edit.overwrite')}</button>
		</div>
	</dialog>
{/if}

<style>
	.toolbar {
		position: sticky;
		top: 0;
		z-index: 10;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin: -1rem -1rem 1rem;
		padding: 0.5rem 1rem;
		border-bottom: 1px solid var(--border);
		background: var(--bg);
	}
	.spacer {
		flex: 1;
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
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.primary {
		background: var(--btn-bg);
		border-color: var(--btn-border);
		color: var(--btn-fg);
	}
	.problems {
		margin: 0 0 1rem;
		padding: 0.75rem 1rem;
		border: 1px solid var(--danger);
		border-radius: var(--radius-lg);
		color: var(--danger);
	}
	.problems p {
		margin: 0 0 0.25rem;
	}
	.board {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		gap: var(--gap-lg);
		align-items: start;
	}
	.section {
		grid-column: span var(--span);
		min-width: 0;
		padding: 0.5rem;
		border: 1px dashed var(--border);
		border-radius: var(--radius-lg);
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 0.5rem;
	}
	h2 {
		display: flex;
		flex: 1;
		align-items: center;
		gap: 0.375rem;
		min-width: 0;
		margin: 0;
		font-size: 1rem;
		font-weight: 600;
	}
	h2 span {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.small {
		padding: 0.125rem 0.5rem;
		font-size: 0.8125rem;
	}
	.cards {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		grid-auto-rows: var(--row-h);
		gap: var(--gap);
		min-height: var(--row-h);
	}
	.cell {
		position: relative;
		grid-column: span var(--w);
		grid-row: span var(--h);
		min-width: 0;
		container-type: inline-size;
	}
	.face {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		width: 100%;
		height: 100%;
		padding: 0.75rem 0.75rem 0.75rem 1.75rem;
		border: none;
		border-radius: var(--radius-lg);
		background: var(--card-surface);
		backdrop-filter: var(--card-backdrop);
		box-shadow: var(--card-shadow);
		text-align: left;
		overflow: hidden;
	}
	@container (max-width: 8rem) {
		.face {
			flex-direction: column;
			justify-content: center;
			gap: 0.25rem;
			padding: 0.375rem 0.375rem 0.375rem 1.5rem;
		}
	}
	/* Long type names end in an ellipsis instead of running under the handle. */
	.type-face {
		min-width: 0;
		max-width: 100%;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.handle {
		touch-action: none;
		cursor: grab;
		padding: 0.25rem;
		border: none;
		background: transparent;
		line-height: 1;
	}
	.cell .handle {
		position: absolute;
		top: 0;
		left: 0;
		bottom: 0;
		z-index: 1;
		width: 1.5rem;
		border-radius: var(--radius-lg) 0 0 var(--radius-lg);
	}
	.dragging {
		opacity: 0.35;
	}
	.grabbed {
		outline: 2px solid var(--accent);
		outline-offset: 2px;
		border-radius: var(--radius-lg);
	}
	.invalid {
		outline: 2px solid var(--danger);
		outline-offset: 2px;
		border-radius: var(--radius-lg);
	}
	.add {
		width: 100%;
		margin-top: 0.5rem;
		border-style: dashed;
		color: var(--muted);
	}
	.add-section {
		margin: 0;
		align-self: stretch;
		min-height: var(--row-h);
	}
	.conflict {
		width: min(28rem, calc(100vw - 2rem));
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		background: var(--bg);
		color: inherit;
		box-shadow: 0 0.5rem 2rem rgb(0 0 0 / 0.3);
	}
	.buttons {
		display: flex;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 0.5rem;
	}
	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
