// A fiscal receipt's printed copy: the journal from the Tax Administration
// portal, with its QR code where a till prints it, just above the closing
// "КРАЈ ФИСКАЛНОГ РАЧУНА" line.

/** The line that closes every fiscal receipt. */
const END = 'КРАЈ ФИСКАЛНОГ РАЧУНА';

/** The journal's lines before and after the QR code. */
export function splitJournal(journal: string): { before: string; after: string } {
	const lines = journal.replace(/\r\n/g, '\n').replace(/\n+$/, '').split('\n');
	const end = lines.findLastIndex((l) => l.includes(END));
	if (end < 0) return { before: lines.join('\n'), after: '' };

	return { before: lines.slice(0, end).join('\n'), after: lines.slice(end).join('\n') };
}

/** Whether link is a receipt verification link on the portal, as the server checks. */
export function isPortalLink(link: string | undefined): link is string {
	if (!link) return false;
	try {
		const u = new URL(link);
		return u.protocol === 'https:' && u.host === 'suf.purs.gov.rs' && u.pathname === '/v/' && !!u.searchParams.get('vl');
	} catch {
		return false;
	}
}
