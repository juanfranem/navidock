// Turns the raw demo recordings (test-results/demos/*.webm, written by
// demos.ts) into the files the docs show (ADR 0056): short loops as GIF,
// the tour as MP4. Needs ffmpeg on the PATH, or its path in $FFMPEG.
// Run by `npm run demos`; `node screenshots/encode.mjs` re-encodes only.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, statSync } from 'node:fs';
import path from 'node:path';

const RAW = path.join(import.meta.dirname, '../test-results/demos');
const OUT = process.env.NAVIDOCK_SHOTS_DIR
	? path.resolve(process.env.NAVIDOCK_SHOTS_DIR)
	: path.join(import.meta.dirname, '../../docs/images');
const FFMPEG = process.env.FFMPEG || 'ffmpeg';
const KB = 1024;

// One shared palette per GIF (palettegen), then ordered dithering that only
// repaints the rectangle that changed: small files for mostly-still screens.
const gif = (/** @type {number} */ fps, /** @type {number} */ width) =>
	`fps=${fps},scale=${width}:-1:flags=lanczos,split[a][b];` +
	`[a]palettegen=max_colors=48:stats_mode=diff[p];` +
	`[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle`;

/** name → output file, ffmpeg output arguments, largest size allowed. */
const TARGETS = [
	{
		name: 'demo-edit',
		file: 'demo-edit.gif',
		max: 2000 * KB,
		args: ['-filter_complex', gif(8, 800)]
	},
	{
		name: 'demo-theme',
		file: 'demo-theme.gif',
		max: 2000 * KB,
		args: ['-filter_complex', gif(8, 800)]
	},
	{
		name: 'tour',
		file: 'tour.mp4',
		max: 3000 * KB,
		// H.264 + yuv420p + faststart: plays in every browser and starts
		// before the whole file is downloaded.
		args: [
			'-c:v',
			'libx264',
			'-preset',
			'slow',
			'-crf',
			'24',
			'-pix_fmt',
			'yuv420p',
			'-vf',
			'fps=25',
			'-movflags',
			'+faststart'
		]
	}
];

mkdirSync(OUT, { recursive: true });
let failed = false;
for (const t of TARGETS) {
	const src = path.join(RAW, `${t.name}.webm`);
	const dst = path.join(OUT, t.file);
	if (!existsSync(src)) {
		console.error(`missing ${src}: record it first (npm run demos)`);
		failed = true;
		continue;
	}
	const run = spawnSync(
		FFMPEG,
		// No audio, no metadata, no encoder timestamps: fewer needless diffs.
		[
			'-v',
			'error',
			'-y',
			'-i',
			src,
			'-an',
			'-map_metadata',
			'-1',
			'-fflags',
			'+bitexact',
			...t.args,
			dst
		],
		{ stdio: 'inherit' }
	);
	if (run.error) {
		console.error(`cannot run ${FFMPEG}: ${run.error.message}. Install ffmpeg or set FFMPEG.`);
		process.exit(1);
	}
	if (run.status !== 0) {
		failed = true;
		continue;
	}
	const size = statSync(dst).size;
	const over = size > t.max;
	console.log(
		`${over ? 'TOO BIG' : 'ok'}  ${t.file}  ${Math.round(size / KB)} kB (limit ${t.max / KB} kB)`
	);
	failed ||= over;
}
process.exit(failed ? 1 : 0);
