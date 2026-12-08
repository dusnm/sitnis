import { describe, expect, it } from 'vitest';
import { downloadable, fileSize, pending } from './exports';
import type { DataExport } from './types';

const ex = (status: DataExport['status'], expires_at?: string): DataExport => ({
	id: status,
	status,
	requested_at: '2026-12-01T10:00:00Z',
	expires_at
});

describe('exports', () => {
	it('knows when one is pending', () => {
		expect(pending([ex('ready'), ex('pending')])).toBe(true);
		expect(pending([ex('ready'), ex('failed')])).toBe(false);
		expect(pending([])).toBe(false);
	});

	it('downloads only ready, unexpired exports', () => {
		const now = Date.parse('2026-12-05T00:00:00Z');
		expect(downloadable(ex('ready', '2026-12-08T10:00:00Z'), now)).toBe(true);
		expect(downloadable(ex('ready', '2026-12-04T10:00:00Z'), now)).toBe(false);
		expect(downloadable(ex('pending'), now)).toBe(false);
		expect(downloadable(ex('failed'), now)).toBe(false);
	});

	it('writes sizes', () => {
		expect(fileSize(512)).toBe('512 B');
		expect(fileSize(482_133)).toBe('482 KB');
		expect(fileSize(1_400_000)).toBe('1,4 MB');
	});
});
