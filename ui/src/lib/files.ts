// Handing a file the app made or fetched to the user: a download, or on
// phones the share sheet (to open it in another app or send it).

/** Saves the file to the device. */
export function saveFile(file: File): void {
	const url = URL.createObjectURL(file);
	const a = document.createElement('a');
	a.href = url;
	a.download = file.name;
	document.body.append(a);
	a.click();
	a.remove();
	setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

/** Whether the device can hand a file of this type to another app (phones). */
export function canShareFiles(type = 'application/pdf'): boolean {
	if (typeof navigator === 'undefined' || !navigator.canShare) return false;
	return navigator.canShare({ files: [new File([''], 'x', { type })] });
}

/**
 * Opens the share sheet with the file; closing it is not an error. When the
 * browser refuses to open it (NotAllowedError: the tap that started a slow
 * download counts as too long ago, or sharing files is blocked), the file
 * is saved instead.
 */
export async function shareFile(file: File, title: string): Promise<void> {
	try {
		await navigator.share({ files: [file], title });
	} catch (err) {
		const name = (err as DOMException)?.name;
		if (name === 'AbortError') return;
		if (name === 'NotAllowedError') {
			saveFile(file);
			return;
		}

		throw err;
	}
}
