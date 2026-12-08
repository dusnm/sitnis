// Copies of the user's personal data: asking for one, watching it get
// ready, and downloading its ZIP.

import { get, post } from './api';
import { saveFile } from './files';
import type { DataExport } from './types';

/** How often to look again while an export is being prepared. */
export const POLL = 10_000;

/** The user's exports, newest first. */
export async function listExports(): Promise<DataExport[]> {
	const { data } = await get<DataExport[]>('/me/exports');
	return [...(data ?? [])].sort((a, b) => b.requested_at.localeCompare(a.requested_at));
}

/** Asks for a new copy; the server allows one a day (429 export_too_soon). */
export async function requestExport(): Promise<DataExport> {
	const { data } = await post<DataExport>('/me/exports');
	return data;
}

/** Saves an export's ZIP to the device. */
export async function downloadExport(e: DataExport): Promise<void> {
	// The API needs the session token, which a plain link can't send.
	const { data } = await get<Blob>(`/me/exports/${e.id}/zip`, { blob: true });
	const day = (e.ready_at ?? e.requested_at).slice(0, 10);
	saveFile(new File([data], `sitnis-podaci-${day}.zip`, { type: 'application/zip' }));
}

/** Whether one of the exports is still being prepared. */
export const pending = (list: DataExport[]) => list.some((e) => e.status === 'pending');

/** Whether an export can be downloaded now (ready and not expired). */
export const downloadable = (e: DataExport, now = Date.now()) =>
	e.status === 'ready' && (!e.expires_at || Date.parse(e.expires_at) > now);

const decimal = new Intl.NumberFormat('sr-Latn-RS', { maximumFractionDigits: 1 });

/** "482 KB", "1,4 MB". */
export function fileSize(bytes: number): string {
	if (bytes < 1000) return `${bytes} B`;
	if (bytes < 1_000_000) return `${Math.round(bytes / 1000)} KB`;
	return `${decimal.format(bytes / 1_000_000)} MB`;
}

/**
 * Loads the exports now and again every POLL while one is pending; set
 * gets each list, fail each error. Returns a function that stops it.
 */
export function watchExports(set: (list: DataExport[]) => void, fail: (err: unknown) => void): () => void {
	let stopped = false;
	let timer: ReturnType<typeof setTimeout> | undefined;

	const load = async () => {
		try {
			const list = await listExports();
			if (stopped) return;
			set(list);
			if (pending(list)) timer = setTimeout(load, POLL);
		} catch (err) {
			if (!stopped) fail(err);
		}
	};

	load();

	return () => {
		stopped = true;
		clearTimeout(timer);
	};
}
