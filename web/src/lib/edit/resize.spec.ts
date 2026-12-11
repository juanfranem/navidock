import { afterEach, describe, expect, it, vi } from 'vitest';
import { resizable } from './resize.js';

type Listener = (e: unknown) => void;

function fakeHandle() {
	const listeners = new Map<string, Listener>();
	const handle = {
		addEventListener: (type: string, fn: Listener) => listeners.set(type, fn),
		removeEventListener: (type: string) => listeners.delete(type),
		setPointerCapture: vi.fn(),
		releasePointerCapture: vi.fn(),
		hasPointerCapture: () => false
	};
	const fire = (type: string, extra: Record<string, unknown> = {}) =>
		listeners.get(type)?.({
			button: 0,
			isPrimary: true,
			pointerId: 1,
			clientX: 0,
			clientY: 0,
			preventDefault() {},
			stopPropagation() {},
			...extra
		});
	return { handle: handle as unknown as HTMLElement, fire };
}

describe('resizable', () => {
	afterEach(() => vi.unstubAllGlobals());

	it('pointercancel calls oncancel and a later pointerup does not call onend', () => {
		vi.stubGlobal('window', { addEventListener() {}, removeEventListener() {} });
		const { handle, fire } = fakeHandle();
		const params = {
			onstart: vi.fn(),
			onmove: vi.fn(),
			onend: vi.fn(),
			oncancel: vi.fn()
		};
		resizable(handle, params);
		fire('pointerdown');
		expect(params.onstart).toHaveBeenCalledOnce();
		fire('pointercancel');
		expect(params.oncancel).toHaveBeenCalledOnce();
		fire('pointerup', { clientX: 50 });
		expect(params.onend).not.toHaveBeenCalled();
	});
});
