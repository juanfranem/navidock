// Serves the built documentation site (../../site, from `make docs`) on
// 127.0.0.1 for the site check (playwright.docs.config.ts). Static files
// only, `index.html` for a directory: what GitHub Pages does.
import { createReadStream, existsSync, statSync } from 'node:fs';
import { createServer } from 'node:http';
import path from 'node:path';

const ROOT = path.resolve(import.meta.dirname, '../../site');
/** @type {Record<string, string>} */
const TYPES = {
	'.html': 'text/html; charset=utf-8',
	'.css': 'text/css',
	'.js': 'text/javascript',
	'.json': 'application/json',
	'.xml': 'application/xml',
	'.svg': 'image/svg+xml',
	'.png': 'image/png',
	'.gif': 'image/gif',
	'.webp': 'image/webp',
	'.mp4': 'video/mp4',
	'.woff2': 'font/woff2'
};

if (!existsSync(path.join(ROOT, 'index.html'))) {
	console.error(`no site in ${ROOT}: build it first (make docs)`);
	process.exit(1);
}

createServer((req, res) => {
	const url = new URL(req.url ?? '/', 'http://localhost');
	let file;
	try {
		file = path.join(ROOT, decodeURIComponent(url.pathname));
	} catch {
		res.writeHead(400).end();
		return;
	}
	if (file !== ROOT && !file.startsWith(ROOT + path.sep)) {
		res.writeHead(403).end();
		return;
	}
	if (existsSync(file) && statSync(file).isDirectory()) file = path.join(file, 'index.html');
	if (!existsSync(file)) {
		res.writeHead(404, { 'Content-Type': 'text/plain' }).end('not found');
		return;
	}
	res.writeHead(200, {
		'Content-Type': TYPES[path.extname(file)] ?? 'application/octet-stream',
		'Content-Length': statSync(file).size
	});
	createReadStream(file).pipe(res);
}).listen(Number(process.env.PORT), '127.0.0.1');
