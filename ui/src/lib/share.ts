// Sending a link to the app's own page, e.g. an expense to someone in the
// household: the share sheet where there is one (phones), else the link
// copied. It's the page's ordinary address, so it opens in the installed
// app where Android has it claim the server's links, and in the browser
// everywhere else.

export interface Link {
	title: string;
	text?: string;
	url: string;
}

/** What happened: shared (or the sheet closed), copied, or neither worked. */
export type Shared = 'shared' | 'copied' | 'failed';

type Nav = Pick<Navigator, 'share' | 'clipboard'>;

/** Opens the share sheet with the link, or copies it where there is none. */
export async function shareLink(link: Link, nav: Nav = navigator): Promise<Shared> {
	if (typeof nav.share === 'function') {
		try {
			await nav.share(link);
			return 'shared';
		} catch (err) {
			// Closing the sheet isn't an error; a refused sheet falls back to copying.
			if ((err as DOMException)?.name === 'AbortError') return 'shared';
		}
	}

	try {
		await nav.clipboard.writeText(link.url);
		return 'copied';
	} catch {
		return 'failed';
	}
}
