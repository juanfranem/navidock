// Pointer Events resize for edit mode (M22o). The action goes on a resize
// handle; it reports the drag in pixels and the component snaps it (snapSize)
// and writes the draft on release. Pointer capture keeps the drag on the
// handle, and the event never reaches the move handle (a separate element).

export interface ResizeParams {
	/** Called once when the drag starts. */
	onstart: (handle: HTMLElement) => void;
	/** Called on every move with the distance from where the drag began. */
	onmove: (dx: number, dy: number) => void;
	/** Called on release. */
	onend: (dx: number, dy: number) => void;
	/** Called when the drag is cancelled (pointercancel). */
	oncancel: () => void;
}

export function resizable(handle: HTMLElement, initial: ResizeParams) {
	let params = initial;
	let active: { id: number; x: number; y: number } | null = null;

	const down = (e: PointerEvent) => {
		if (e.button !== 0 || !e.isPrimary || active) return;
		e.preventDefault();
		e.stopPropagation();
		active = { id: e.pointerId, x: e.clientX, y: e.clientY };
		handle.setPointerCapture(e.pointerId);
		params.onstart(handle);
	};
	const move = (e: PointerEvent) => {
		if (!active || e.pointerId !== active.id) return;
		params.onmove(e.clientX - active.x, e.clientY - active.y);
	};
	const up = (e: PointerEvent) => {
		if (!active || e.pointerId !== active.id) return;
		const { x, y } = active;
		active = null;
		params.onend(e.clientX - x, e.clientY - y);
	};
	const cancel = (e: PointerEvent) => {
		if (!active || e.pointerId !== active.id) return;
		active = null;
		params.oncancel();
	};

	// Escape puts the original size back; the rest of the gesture is ignored.
	const key = (e: KeyboardEvent) => {
		if (!active || e.key !== 'Escape') return;
		e.preventDefault();
		e.stopPropagation();
		const id = active.id;
		active = null;
		if (handle.hasPointerCapture(id)) handle.releasePointerCapture(id);
		params.oncancel();
	};

	window.addEventListener('keydown', key, true);
	handle.addEventListener('pointerdown', down);
	handle.addEventListener('pointermove', move);
	handle.addEventListener('pointerup', up);
	handle.addEventListener('pointercancel', cancel);
	return {
		update(next: ResizeParams) {
			params = next;
		},
		destroy() {
			window.removeEventListener('keydown', key, true);
			handle.removeEventListener('pointerdown', down);
			handle.removeEventListener('pointermove', move);
			handle.removeEventListener('pointerup', up);
			handle.removeEventListener('pointercancel', cancel);
		}
	};
}
