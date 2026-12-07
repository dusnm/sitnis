import { afterEach, describe, expect, it, vi } from 'vitest';
import { shareFile } from './files';

// A stand-in for the page: the share sheet's answer, and the <a download>
// that saveFile clicks.
function page(share: () => Promise<void>) {
	const clicked: string[] = [];
	vi.stubGlobal('navigator', { share: vi.fn(share) });
	vi.stubGlobal('document', {
		createElement: () => {
			const a = { href: '', download: '', click: () => clicked.push(a.download), remove: () => {} };
			return a;
		},
		body: { append: () => {} }
	});
	vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:x');
	vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});

	return clicked;
}

const file = new File(['x'], 'stavke.xlsx');
const refused = (name: string) => () => Promise.reject(new DOMException('no', name));

describe('shareFile', () => {
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.restoreAllMocks();
	});

	it('shares the file', async () => {
		const clicked = page(() => Promise.resolve());
		await shareFile(file, 'Sitniš');
		expect(clicked).toEqual([]);
	});

	it('takes closing the share sheet as done', async () => {
		const clicked = page(refused('AbortError'));
		await shareFile(file, 'Sitniš');
		expect(clicked).toEqual([]);
	});

	it('saves the file when the browser refuses to share it', async () => {
		const clicked = page(refused('NotAllowedError'));
		await shareFile(file, 'Sitniš');
		expect(clicked).toEqual(['stavke.xlsx']);
	});

	it('passes on other errors', async () => {
		page(refused('DataError'));
		await expect(shareFile(file, 'Sitniš')).rejects.toThrow('no');
	});
});
