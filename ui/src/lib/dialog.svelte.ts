// Confirmation dialogs in the app's own design, in place of the browser's
// confirm(): `if (!(await ask({...}))) return;`. One dialog is open at a
// time; the root layout shows it (lib/components/ConfirmDialog.svelte).

export interface Ask {
	title: string;
	/** What happens, in a sentence or two. */
	message?: string;
	/** The confirming button's label: the action, e.g. "Obriši". */
	confirm: string;
	/** "Otkaži" by default. */
	cancel?: string;
	/** A destructive action: the confirming button is red, and Cancel has the focus. */
	danger?: boolean;
}

export const dialog = $state<{ current: (Ask & { resolve: (ok: boolean) => void }) | null }>({ current: null });

/** Asks for confirmation; true when confirmed, false when cancelled. */
export function ask(a: Ask): Promise<boolean> {
	// A new question cancels one still open.
	dialog.current?.resolve(false);
	return new Promise((resolve) => {
		dialog.current = {
			...a,
			resolve: (ok) => {
				dialog.current = null;
				resolve(ok);
			}
		};
	});
}
