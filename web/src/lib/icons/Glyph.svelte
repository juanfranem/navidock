<script lang="ts">
	import { GLYPHS, type GlyphId } from './glyphs.js';

	let { id, size = 16 }: { id: GlyphId; size?: number } = $props();
</script>

<svg
	class="glyph"
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width="2"
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
	focusable="false"
>
	<path d={GLYPHS[id]} />
</svg>

<style>
	.glyph {
		flex: none;
	}
</style>
