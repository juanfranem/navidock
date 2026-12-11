<script lang="ts">
	import { tick } from 'svelte';
	import { flip } from 'svelte/animate';
	import Glyph from '#lib/icons/Glyph.svelte';
	import { motionMs } from '#lib/motion/motion.js';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import LinkFace from '#lib/components/cards/LinkFace.svelte';
	import { newId } from '#lib/config/ids.js';
	import { isHostType } from '#lib/config/hostTypes.js';
	import { boardColumns } from '#lib/config/layout.js';
	import { editMode, stopEditing } from '#lib/config/mode.svelte.js';
	import { duplicateCard, moveCard, moveSection, type CardPos } from '#lib/config/moves.js';
	import { configState } from '#lib/config/state.svelte.js';
	import type { Card, LinkOptions, Section } from '#lib/config/types.js';
	import { locale, t } from '#lib/i18n/index.js';
	import { catalogState } from '#lib/integrations/catalog.svelte.js';
	import { openConnection } from '#lib/settings/links.js';
	import ServiceLogo from '#lib/logos/ServiceLogo.svelte';
	import { defaultOptions } from '#lib/integrations/fields.js';
	import IntegrationDialog from '#lib/integrations/IntegrationDialog.svelte';
	import MissingPluginDialog from '#lib/integrations/MissingPluginDialog.svelte';
	import { integrationText } from '#lib/integrations/text.js';
	import TypePicker from '#lib/integrations/TypePicker.svelte';
	import CardBody from '#lib/components/CardBody.svelte';
	import BoardDialog from './BoardDialog.svelte';
	import CardActions from './CardActions.svelte';
	import CardDialog from './CardDialog.svelte';
	import BookmarksDialog from './BookmarksDialog.svelte';
	import SearchDialog from './SearchDialog.svelte';
	import ClockDialog from './ClockDialog.svelte';
	import CountdownDialog from './CountdownDialog.svelte';
	import EmbedDialog from './EmbedDialog.svelte';
	import NoteDialog from './NoteDialog.svelte';
	import { locate } from './paths.js';
	import SaveBar from './SaveBar.svelte';
	import SaveMessages from './SaveMessages.svelte';
	import SectionDialog from './SectionDialog.svelte';
	import { resizable } from './resize.js';
	import { DEFAULT_LIMITS, sizeFromKey, sizeLabel, snapSize } from './sizePicker.js';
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

	// The save bar lists the problems; here they only mark the cards they point at.
	const located = $derived(
		editor.failure?.kind === 'invalid'
			? editor.failure.problems.map((p) =>
					locate((editor.failure as { sent: typeof draft }).sent, p.path, untitled)
				)
			: []
	);
	const invalidIds = $derived(new Set(located.flatMap((l) => [l.card, l.section].filter(Boolean))));

	// --- forms ---
	type Form =
		| { kind: 'board'; isNew: boolean; value: BoardValue }
		| { kind: 'section'; id?: string; value: SectionValue }
		| { kind: 'card'; section: string; id?: string; value: CardValue }
		| { kind: 'picker'; section: string };
	let form = $state<Form | null>(null);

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

	/** Deletes a card, then focuses the next card's move handle, else the previous one's, else "+ Add card". */
	function deleteCard(id: string, label: string) {
		if (!confirm($t('edit.deleteCardConfirm', { label }))) return;
		const pos = findCard(id);
		const siblings = board?.sections.find((s) => s.id === pos?.section)?.cards ?? [];
		const at = siblings.findIndex((c) => c.id === id);
		const neighbour = siblings[at + 1] ?? siblings[at - 1];
		editor.apply((d) => {
			for (const s of d.boards.flatMap((b) => b.sections))
				s.cards = s.cards.filter((c) => c.id !== id);
		});
		form = null;
		live = $t('edit.cardDeleted', { title: label });
		void (async () => {
			await tick();
			const target = neighbour
				? document.querySelector<HTMLElement>(`[data-handle="${neighbour.id}"]`)
				: document.querySelector<HTMLElement>(`[data-add="${pos?.section}"]`);
			target?.focus();
		})();
	}

	/** Adds a copy right after the card, moves focus to it and announces it. */
	function duplicate(id: string) {
		const pos = findCard(id);
		if (!pos) return;
		const copyId = newId(draft);
		try {
			editor.apply((d) => duplicateCard(d, id, copyId));
		} catch (e) {
			if (!(e instanceof RangeError)) throw e;
			live = $t('edit.sectionFull');
			return;
		}
		live = $t('edit.cardDuplicated', {
			label: cardLabel(pos.card),
			position: pos.index + 2,
			total: board!.sections.find((s) => s.id === pos.section)!.cards.length,
			section: board!.sections.find((s) => s.id === pos.section)!.title || untitled
		});
		void refocus(copyId);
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

	// Cards that are in the saved file: only they have a body worth showing. A card
	// added in this session has no value yet, and a frame would load a page.
	const savedIds = $derived(
		new Set(
			(configState.doc?.boards ?? []).flatMap((b) =>
				b.sections.flatMap((s) => s.cards.map((c) => c.id))
			)
		)
	);
	const isPlaceholder = (c: Card) => c.type === 'embed' || !savedIds.has(c.id);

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

	// --- resizing by dragging (M22o) ---
	/** The drag in progress: the snapped size and the pixels the outline needs. */
	let resizing = $state<{
		id: string;
		kind: 'card' | 'section';
		start: { w: number; h: number };
		size: { w: number; h: number };
		unit: { w: number; h: number };
		gap: number;
		height: number;
	} | null>(null);

	function startResize(kind: 'card' | 'section', id: string, handle: HTMLElement) {
		if (kind === 'card') {
			const cells = handle.closest<HTMLElement>('.cards');
			const card = findCard(id)?.card;
			if (!cells || !card) return;
			const cs = getComputedStyle(cells);
			const gap = parseFloat(cs.columnGap) || 0;
			const cols = parseInt(cells.style.getPropertyValue('--cols'), 10) || 4;
			const row = parseFloat(cs.gridAutoRows) || 0;
			const colW = (cells.clientWidth - gap * (cols - 1)) / cols;
			const start = { w: card.w, h: card.h };
			resizing = {
				id,
				kind,
				start,
				size: start,
				unit: { w: colW + gap, h: row + (parseFloat(cs.rowGap) || 0) },
				gap,
				height: 0
			};
		} else {
			const sec = board?.sections.find((x) => x.id === id);
			const el = handle.closest<HTMLElement>('.section');
			if (!sec || !el || !container) return;
			const gap = parseFloat(getComputedStyle(container).columnGap) || 0;
			const start = { w: Math.min(sec.span, columns), h: 1 };
			resizing = {
				id,
				kind,
				start,
				size: start,
				unit: { w: (container.clientWidth + gap) / columns, h: 0 },
				gap,
				height: el.getBoundingClientRect().height
			};
		}
	}

	/** Cards: the picker limits. Sections: the visible columns, one row (a narrow screen stores at most that). */
	function resizeLimits(kind: 'card' | 'section') {
		return kind === 'card' ? DEFAULT_LIMITS : { minW: 1, maxW: columns, minH: 1, maxH: 1 };
	}

	/** Writes a new size into the draft: a card's w x h or a section's span. */
	function applySize(kind: 'card' | 'section', id: string, size: { w: number; h: number }) {
		editor.apply((d) => {
			for (const b of d.boards)
				for (const sec of b.sections) {
					if (kind === 'section' && sec.id === id) sec.span = size.w;
					for (const c of sec.cards)
						if (kind === 'card' && c.id === id) {
							c.w = size.w;
							c.h = size.h;
						}
				}
		});
	}

	function moveResize(dx: number, dy: number) {
		if (!resizing) return;
		resizing.size = snapSize(resizing.start, dx, dy, resizing.unit, resizeLimits(resizing.kind));
	}

	function endResize(dx: number, dy: number) {
		if (!resizing) return;
		moveResize(dx, dy);
		const { id, kind, size, start } = resizing;
		resizing = null;
		if (size.w === start.w && size.h === start.h) return;
		applySize(kind, id, size);
	}

	/** Arrow keys on a focused handle: one unit at a time, within the limits (AC5). */
	function keyResize(e: KeyboardEvent, kind: 'card' | 'section', id: string, label: string) {
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		const found = kind === 'card' ? findCard(id)?.card : undefined;
		const sec = kind === 'section' ? board?.sections.find((x) => x.id === id) : undefined;
		const current = found
			? { w: found.w, h: found.h }
			: sec
				? { w: Math.min(sec.span, columns), h: 1 }
				: null;
		if (!current) return;
		const next = sizeFromKey(current, e.key, resizeLimits(kind));
		if (!next) return;
		e.preventDefault();
		if (next.w !== current.w || next.h !== current.h) applySize(kind, id, next);
		const size =
			kind === 'card'
				? sizeLabel(next.w, next.h)
				: $t(next.w === 1 ? 'edit.columnsOne' : 'edit.columnsMany', { n: next.w });
		live = $t('edit.resized', { label, size });
	}

	/** The outline of the snapped size, from the item's top-left corner. */
	const outlineStyle = (r: NonNullable<typeof resizing>) =>
		`width:${r.size.w * r.unit.w - r.gap}px;height:${
			r.kind === 'card' ? r.size.h * r.unit.h - r.gap : r.height
		}px`;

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
	<a class="settings-link" href={resolve('/settings/[section]', { section: 'general' })}>
		{$t('menu.settings')}
	</a>
	<span class="spacer"></span>
	<SaveBar {editor} onsaved={stopEditing} onleave={leave} />
</div>
<SaveMessages {editor} onconnection={(id: string) => openConnection(id)} />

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
							<!-- The card as the dashboard shows it: dimmed, inert, its last saved value. -->
							{#if !isPlaceholder(card)}
								<div class="body" inert aria-hidden="true">
									<CardBody {card} layout={section.layout ?? 'grid'} frozen />
								</div>
							{/if}
							<!-- Over the body, transparent: names the card and opens its form. A card without a body shows logo and name here. -->
							<button
								type="button"
								class="face"
								class:placeholder={isPlaceholder(card)}
								tabindex="-1"
								disabled={!editable(card.type)}
								data-testid={isPlaceholder(card) ? 'card-placeholder' : undefined}
								onclick={() => openCard(section.id, card)}
							>
								{#if card.type === 'link'}
									{#if isPlaceholder(card)}
										<LinkFace options={card.options as LinkOptions} />
									{:else}
										<span class="type-face" title={label}>{label}</span>
									{/if}
								{:else if isHostType(card.type)}
									{#if isPlaceholder(card)}
										<ServiceLogo manifest={{ id: card.type, name: label }} />
									{/if}
									<span class="type-face" title={label} data-testid="host-face">{label}</span>
								{:else}
									{#if isPlaceholder(card)}
										{@const m = catalogState.lookup(card.type)?.manifest}
										<ServiceLogo
											manifest={{
												id: m?.id ?? card.type,
												category: m?.category,
												name: typeLabel(card.type)
											}}
										/>
									{/if}
									<span
										class="type-face"
										title={typeLabel(card.type)}
										data-testid="integration-face"
									>
										{typeLabel(card.type)}
									</span>
								{/if}
							</button>
							<CardActions
								{label}
								canEdit={editable(card.type)}
								onedit={() => openCard(section.id, card)}
								onduplicate={() => duplicate(card.id)}
								ondelete={() => deleteCard(card.id, label)}
							/>
							{#if (section.layout ?? 'grid') !== 'list'}
								{#if resizing?.id === card.id}
									<div
										class="outline"
										style={outlineStyle(resizing)}
										data-testid="resize-outline"
										data-size={`${resizing.size.w}x${resizing.size.h}`}
									></div>
								{/if}
								<button
									type="button"
									class="resize"
									data-testid="resize-handle"
									aria-label={$t('edit.resizeHandle', { label: label })}
									onkeydown={(e) => keyResize(e, 'card', card.id, label)}
									onkeyup={noSpaceClick}
									use:resizable={{
										onstart: (h) => startResize('card', card.id, h),
										onmove: moveResize,
										onend: endResize,
										oncancel: () => (resizing = null)
									}}
								>
									<span aria-hidden="true">◢</span>
								</button>
							{/if}
						</div>
					{/each}
				</div>
				{#if resizing?.id === section.id}
					<div
						class="outline"
						style={outlineStyle(resizing)}
						data-testid="resize-outline"
						data-size={`${resizing.size.w}x${resizing.size.h}`}
					></div>
				{/if}
				<button
					type="button"
					class="resize"
					data-testid="resize-handle"
					aria-label={$t('edit.resizeHandle', { label: section.title || untitled })}
					onkeydown={(e) => keyResize(e, 'section', section.id, section.title || untitled)}
					onkeyup={noSpaceClick}
					use:resizable={{
						onstart: (h) => startResize('section', section.id, h),
						onmove: moveResize,
						onend: endResize,
						oncancel: () => (resizing = null)
					}}
				>
					<span aria-hidden="true">◢</span>
				</button>
				<button
					type="button"
					class="add"
					data-add={section.id}
					onclick={() => openCard(section.id)}
				>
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
			id={f.id}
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
	button,
	.settings-link {
		padding: 0.375rem 0.75rem;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		color: inherit;
		font: inherit;
		cursor: pointer;
	}
	.settings-link {
		text-decoration: none;
	}
	button:disabled {
		opacity: 0.5;
		cursor: default;
	}
	.board {
		display: grid;
		grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
		gap: var(--gap-lg);
		align-items: start;
	}
	.section {
		position: relative;
		grid-column: span var(--span);
		min-width: 0;
		padding: 0.5rem 0.5rem 2rem;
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
		min-height: 1.5rem;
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
	/* The real body, dimmed; the face above it takes the clicks. */
	.body {
		height: 100%;
		opacity: 0.55;
		pointer-events: none;
	}
	/* No body to show: logo and name, as the box showed before real cards. */
	.face.placeholder {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		border: 1px dashed var(--muted);
		background: var(--card-surface);
	}
	/* A narrow cell (1x1): the name goes under the handle's corner, under the icon. */
	@container (max-width: 8rem) {
		.cell .face {
			padding: 1.75rem 0.375rem 0.375rem;
		}
		.cell .resize {
			right: auto;
			bottom: 0.125rem;
			left: 0.125rem;
			cursor: nesw-resize;
		}
		.face.placeholder {
			flex-direction: column;
			justify-content: center;
			gap: 0.25rem;
		}
	}
	.placeholder .type-face {
		color: inherit;
	}
	.face {
		position: absolute;
		inset: 0;
		display: block;
		padding: 0.75rem 0.75rem 0.75rem 2.25rem;
		border: none;
		border-radius: var(--radius-lg);
		background: transparent;
		text-align: left;
		overflow: hidden;
	}
	/* The card's name for assistive tech and tests; the body already shows it. */
	.type-face {
		display: block;
		min-width: 0;
		max-width: 100%;
		overflow: hidden;
		color: transparent;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.handle {
		touch-action: none;
		cursor: grab;
		min-width: 1.5rem;
		min-height: 1.5rem;
		padding: 0.25rem;
		border: none;
		background: transparent;
		line-height: 1;
	}
	/* Its own corner of the card, on a solid chip so it never reads as part of the content. */
	.cell .handle {
		position: absolute;
		top: 0.25rem;
		left: 0.25rem;
		z-index: 1;
		width: 1.5rem;
		height: 1.5rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		opacity: 0.9;
	}
	.resize {
		position: absolute;
		right: 0.25rem;
		bottom: 0.25rem;
		z-index: 1;
		width: 1.5rem;
		height: 1.5rem;
		padding: 0;
		border: 1px solid var(--border);
		border-radius: var(--radius-md);
		background: var(--card-bg);
		line-height: 1;
		opacity: 0.9;
		cursor: nwse-resize;
		touch-action: none;
	}
	.outline {
		position: absolute;
		top: 0;
		left: 0;
		z-index: 2;
		border: 2px dashed var(--accent);
		border-radius: var(--radius-lg);
		pointer-events: none;
		/* Motion tokens: zero under reduced motion, so the outline jumps (M22o AC8). */
		transition:
			width var(--motion-fast) var(--ease-out),
			height var(--motion-fast) var(--ease-out);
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
	.visually-hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
