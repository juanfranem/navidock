// Pointer Events drag & drop for edit mode (ADR 0006). The action goes on a
// drag handle; it never touches the list itself. It reports where the pointer
// is over the drop targets and the component applies a pure move to the
// draft, so Svelte re-renders the new order.
//
// Drop targets are marked in the DOM:
//   data-drop="card" data-section=<id> data-index=<i>   a card cell
//   data-drop="cards" data-section=<id>                 a section's card list (end / empty)
//   data-drop="section" data-index=<i>                  a section
// The draggable element is the handle's closest [data-sortable-item].

export type DropTarget =
	{ kind: 'card'; section: string; index: number } | { kind: 'section'; index: number };

export interface SortableParams {
	kind: 'card' | 'section';
	/** Called whenever the insertion point under the pointer changes. */
	onover: (target: DropTarget) => void;
	onstart?: () => void;
	onend?: () => void;
}

const THRESHOLD = 5;
const EDGE = 48;
const SCROLL_STEP = 12;

/**
 * Where an item dropped over `el` at (x, y) goes, as an index in the list it
 * is in now (counting the dragged item): before or after `el`.
 */
function after(el: Element, x: number, y: number): boolean {
	const r = el.getBoundingClientRect();
	const parent = el.parentElement?.getBoundingClientRect();
	// Items sharing a row are ordered left to right; full-width ones top to bottom.
	const horizontal = parent ? r.width < parent.width * 0.9 : false;
	return horizontal ? x > r.left + r.width / 2 : y > r.top + r.height / 2;
}

export function targetAt(kind: 'card' | 'section', x: number, y: number): DropTarget | null {
	for (const el of document.elementsFromPoint(x, y)) {
		if (!(el instanceof HTMLElement)) continue;
		const drop = el.dataset.drop;
		if (kind === 'card' && drop === 'card') {
			const index = Number(el.dataset.index) + (after(el, x, y) ? 1 : 0);
			return { kind: 'card', section: el.dataset.section ?? '', index };
		}
		if (kind === 'card' && drop === 'cards') {
			// In a gap between cards (or an empty list): go next to the nearest card.
			const section = el.dataset.section ?? '';
			let best: { cell: HTMLElement; d: number } | null = null;
			for (const cell of el.querySelectorAll<HTMLElement>('[data-drop="card"]')) {
				const r = cell.getBoundingClientRect();
				const d = Math.hypot(x - (r.left + r.width / 2), y - (r.top + r.height / 2));
				if (!best || d < best.d) best = { cell, d };
			}
			if (!best) return { kind: 'card', section, index: 0 };
			const index = Number(best.cell.dataset.index) + (after(best.cell, x, y) ? 1 : 0);
			return { kind: 'card', section, index };
		}
		if (kind === 'section' && drop === 'section') {
			return { kind: 'section', index: Number(el.dataset.index) + (after(el, x, y) ? 1 : 0) };
		}
	}
	return null;
}

export function sortable(handle: HTMLElement, initial: SortableParams) {
	let params = initial;

	function onPointerDown(down: PointerEvent) {
		if (down.button !== 0 || !down.isPrimary) return;
		const item = handle.closest<HTMLElement>('[data-sortable-item]');
		if (!item) return;
		const id = down.pointerId;
		let x = down.clientX;
		let y = down.clientY;
		let ghost: HTMLElement | null = null;
		let frame = 0;
		// The drag is tracked on window: a move can re-create the handle's
		// element (e.g. when a card changes section), which destroys this action.
		const p = params;

		const start = () => {
			const r = item.getBoundingClientRect();
			ghost = item.cloneNode(true) as HTMLElement;
			Object.assign(ghost.style, {
				position: 'fixed',
				left: `${r.left}px`,
				top: `${r.top}px`,
				width: `${r.width}px`,
				height: `${r.height}px`,
				margin: '0',
				pointerEvents: 'none',
				opacity: '0.85',
				zIndex: '1000'
			});
			ghost.removeAttribute('data-sortable-item');
			ghost.setAttribute('aria-hidden', 'true');
			ghost.dataset.ghost = '';
			document.body.append(ghost);
			p.onstart?.();
			frame = requestAnimationFrame(tick);
		};

		const update = () => {
			if (!ghost) return;
			// The ghost is position: fixed, so it follows the pointer in viewport terms.
			ghost.style.transform = `translate(${x - down.clientX}px, ${y - down.clientY}px)`;
			const target = targetAt(p.kind, x, y);
			if (target) p.onover(target);
		};

		// Auto-scroll while the pointer is near the top or bottom edge.
		const tick = () => {
			const step = y < EDGE ? -SCROLL_STEP : y > innerHeight - EDGE ? SCROLL_STEP : 0;
			if (step) {
				scrollBy(0, step);
				update();
			}
			frame = requestAnimationFrame(tick);
		};

		const move = (e: PointerEvent) => {
			if (e.pointerId !== id) return;
			x = e.clientX;
			y = e.clientY;
			if (!ghost) {
				if (Math.hypot(x - down.clientX, y - down.clientY) < THRESHOLD) return;
				start();
			}
			e.preventDefault();
			update();
		};

		const end = (e: PointerEvent) => {
			if (e.pointerId !== id) return;
			removeEventListener('pointermove', move);
			removeEventListener('pointerup', end);
			removeEventListener('pointercancel', end);
			if (!ghost) return; // a tap: the handle's own click handler runs
			cancelAnimationFrame(frame);
			ghost.remove();
			// Swallow the click that may follow the drag so it does not open the
			// editor; drop the listener on the next task if no click came.
			const swallow = (c: MouseEvent) => c.stopPropagation();
			addEventListener('click', swallow, { capture: true, once: true });
			setTimeout(() => removeEventListener('click', swallow, { capture: true }), 0);
			p.onend?.();
		};

		addEventListener('pointermove', move, { passive: false });
		addEventListener('pointerup', end);
		addEventListener('pointercancel', end);
	}

	handle.addEventListener('pointerdown', onPointerDown);
	return {
		update(next: SortableParams) {
			params = next;
		},
		destroy() {
			handle.removeEventListener('pointerdown', onPointerDown);
		}
	};
}
