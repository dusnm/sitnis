import { describe, expect, it } from 'vitest';
import { compareVersions, parseVersion, release, releases, updatedSince } from './changelog';

describe('changelog', () => {
	it('parses releases only', () => {
		expect(parseVersion('1.10.2')).toEqual([1, 10, 2]);
		expect(parseVersion('v1.0.0')).toEqual([1, 0, 0]);
		expect(parseVersion('dev-1796757241429')).toBeNull();
		expect(parseVersion('1.0')).toBeNull();
	});

	it('compares by number, not text', () => {
		expect(compareVersions([1, 9, 0], [1, 10, 0])).toBeLessThan(0);
		expect(compareVersions([2, 0, 0], [1, 10, 0])).toBeGreaterThan(0);
		expect(compareVersions([1, 0, 0], [1, 0, 0])).toBe(0);
	});

	it('tells about an update between releases, upwards', () => {
		expect(updatedSince('1.0.0', '1.1.0')).toBe(true);
		expect(updatedSince(null, '1.1.0')).toBe(false);
		expect(updatedSince('1.1.0', '1.1.0')).toBe(false);
		expect(updatedSince('1.1.0', '1.0.0')).toBe(false);
		expect(updatedSince('dev-1', '1.1.0')).toBe(false);
		expect(updatedSince('1.0.0', 'dev-2')).toBe(false);
	});

	it('lists releases newest first, each once', () => {
		const versions = releases.map((r) => parseVersion(r.version));
		expect(versions.every(Boolean)).toBe(true);
		for (let i = 1; i < versions.length; i++) {
			expect(compareVersions(versions[i - 1]!, versions[i]!)).toBeGreaterThan(0);
		}
		expect(release(releases[0].version)).toBe(releases[0]);
		expect(release('0.0.1')).toBeUndefined();
	});
});
