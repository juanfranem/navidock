import { Tween } from 'svelte/motion';
import { cubicOut } from 'svelte/easing';
import { motionMs } from './motion.js';

/**
 * A number that glides to each new value over --motion-slow (ADR 0086). The
 * first value is shown at once; with reduced motion the duration is 0 and
 * every change is immediate. A component calls `to` from an `$effect`.
 */
export class NumberTween {
	#tween: Tween<number>;

	constructor(value: number) {
		this.#tween = new Tween(value, { easing: cubicOut });
	}

	/** The value to show now, between the last one and the target. */
	get value(): number {
		return this.#tween.current;
	}

	to(target: number): void {
		void this.#tween.set(target, {
			duration: Number.isFinite(this.#tween.current) ? motionMs('slow') : 0
		});
	}
}

/** Digits after the point of a plain decimal text ("21.5" is 1); undefined for anything else. */
export function decimalsOf(text: string): number | undefined {
	const m = /^-?\d+(?:\.(\d+))?$/.exec(text.trim());
	return m ? (m[1]?.length ?? 0) : undefined;
}
