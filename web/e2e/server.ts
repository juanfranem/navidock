import os from 'node:os';
import path from 'node:path';

// Where the e2e server listens and keeps its data. NAVIDOCK_E2E_PORT lets
// several checkouts run the suite at once: each port gets its own server and
// data dir, so a run never reuses another checkout's server.
export const port = Number(process.env.NAVIDOCK_E2E_PORT ?? 4173);
export const addr = `127.0.0.1:${port}`;
export const origin = `http://${addr}`;
export const dataDir = path.join(
	os.tmpdir(),
	port === 4173 ? 'navidock-e2e' : `navidock-e2e-${port}`
);
