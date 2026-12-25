import { describe, expect, it, vi } from 'vitest';
import { shareLink } from './share';

const link = { title: 'MAXI', text: 'MAXI, 2. dec', url: 'https://sitnis.example.rs/expenses/1' };

function nav(share?: (data: ShareData) => Promise<void>, write = vi.fn(async (_: string) => {})) {
	return { share, clipboard: { writeText: write } } as unknown as Pick<Navigator, 'share' | 'clipboard'>;
}

describe('shareLink', () => {
	it('opens the share sheet where there is one', async () => {
		const share = vi.fn(async () => {});
		const write = vi.fn(async () => {});
		expect(await shareLink(link, nav(share, write))).toBe('shared');
		expect(share).toHaveBeenCalledWith(link);
		expect(write).not.toHaveBeenCalled();
	});

	it('takes a closed sheet as done, without copying', async () => {
		const write = vi.fn(async () => {});
		const share = vi.fn(async () => {
			throw new DOMException('closed', 'AbortError');
		});
		expect(await shareLink(link, nav(share, write))).toBe('shared');
		expect(write).not.toHaveBeenCalled();
	});

	it('copies the link when the sheet is refused', async () => {
		const write = vi.fn(async () => {});
		const share = vi.fn(async () => {
			throw new DOMException('no', 'NotAllowedError');
		});
		expect(await shareLink(link, nav(share, write))).toBe('copied');
		expect(write).toHaveBeenCalledWith(link.url);
	});

	it('copies the link without a share sheet', async () => {
		const write = vi.fn(async () => {});
		expect(await shareLink(link, nav(undefined, write))).toBe('copied');
		expect(write).toHaveBeenCalledWith(link.url);
	});

	it('fails when the clipboard refuses too', async () => {
		const write = vi.fn(async () => {
			throw new Error('denied');
		});
		expect(await shareLink(link, nav(undefined, write))).toBe('failed');
	});
});
