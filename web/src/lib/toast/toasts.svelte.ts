/** Short messages shown at the bottom of the page. Texts arrive translated and are only ever shown as text. */
export type ToastKind = 'ok' | 'error';

export interface Toast {
	id: number;
	kind: ToastKind;
	text: string;
}

const MAX = 3;
const LIFETIME_MS: Record<ToastKind, number> = { ok: 4000, error: 8000 };

interface Timer {
	handle?: ReturnType<typeof setTimeout>;
	left: number;
	started: number;
	/** Why it is held: the pointer is over it, the focus is inside it. */
	holds: Set<PauseReason>;
}

export type PauseReason = 'hover' | 'focus';

class Toasts {
	items = $state<Toast[]>([]);
	#next = 1;
	#timers = new Map<number, Timer>();

	push(t: { kind: ToastKind; text: string }): void {
		if (this.items.some((i) => i.kind === t.kind && i.text === t.text)) return;
		const toast: Toast = { id: this.#next++, kind: t.kind, text: t.text };
		const next = [...this.items, toast];
		while (next.length > MAX) this.#forget(next.shift()!.id);
		this.items = next;
		this.#start(toast.id, LIFETIME_MS[t.kind]);
	}

	dismiss(id: number): void {
		this.#forget(id);
		this.items = this.items.filter((i) => i.id !== id);
	}

	/** The pointer or the focus is on the message: keep it until both are gone. */
	pause(id: number, reason: PauseReason): void {
		const timer = this.#timers.get(id);
		if (!timer) return;
		timer.holds.add(reason);
		if (timer.handle === undefined) return;
		clearTimeout(timer.handle);
		timer.handle = undefined;
		timer.left = Math.max(0, timer.left - (Date.now() - timer.started));
	}

	resume(id: number, reason: PauseReason): void {
		const timer = this.#timers.get(id);
		if (!timer) return;
		timer.holds.delete(reason);
		if (timer.holds.size === 0 && timer.handle === undefined) this.#start(id, timer.left);
	}

	clear(): void {
		for (const id of [...this.#timers.keys()]) this.#forget(id);
		this.items = [];
	}

	#start(id: number, ms: number): void {
		this.#timers.set(id, {
			holds: this.#timers.get(id)?.holds ?? new Set(),
			left: ms,
			started: Date.now(),
			handle: setTimeout(() => this.dismiss(id), ms)
		});
	}

	#forget(id: number): void {
		const timer = this.#timers.get(id);
		if (timer?.handle !== undefined) clearTimeout(timer.handle);
		this.#timers.delete(id);
	}
}

export const toasts = new Toasts();
