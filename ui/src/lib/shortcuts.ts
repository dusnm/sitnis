// Keyboard shortcuts: one list, which the handlers match against and the
// shortcut map (ShortcutsDialog, opened with ?) shows. "mod" is Ctrl, or
// ⌘ on a Mac.

/**
 * A key, with the modifiers it needs; key is KeyboardEvent.key, lower
 * case. after is a key pressed just before it: G, then P.
 */
export interface Combo {
	key: string;
	mod?: boolean;
	shift?: boolean;
	after?: string;
}

export interface Shortcut {
	id: string;
	/** What it does, as the map says it. */
	label: string;
	/** Any one of these does it; the map shows them all. */
	combos: Combo[];
	/** Only on a computer's wide layout (not in the phone's). */
	wide?: boolean;
	/** For the server's administrators only. */
	admin?: boolean;
	/** The page it goes to. */
	href?: string;
}

export interface ShortcutGroup {
	id: string;
	title: string;
	shortcuts: Shortcut[];
}

export const groups: ShortcutGroup[] = [
	{
		id: 'everywhere',
		title: 'Svuda',
		shortcuts: [
			{ id: 'search', label: 'Pretraga', combos: [{ key: 'k', mod: true }, { key: '/' }] },
			{ id: 'bookmarked', label: 'Obeleženi troškovi', combos: [{ key: 'o' }] },
			{ id: 'menu', label: 'Skupi ili proširi meni', combos: [{ key: 'b', mod: true }], wide: true },
			{ id: 'shortcuts', label: 'Prečice na tastaturi', combos: [{ key: '?' }, { key: '/', mod: true }] }
		]
	},
	{
		id: 'go',
		title: 'Idi na',
		shortcuts: [
			{ id: 'go-home', label: 'Početna', href: '/home', combos: [{ after: 'g', key: 'p' }] },
			{ id: 'go-expenses', label: 'Troškovi', href: '/expenses', combos: [{ after: 'g', key: 't' }] },
			{ id: 'go-scan', label: 'Skeniraj', href: '/scan', combos: [{ after: 'g', key: 'k' }] },
			{ id: 'go-stats', label: 'Statistika', href: '/stats', combos: [{ after: 'g', key: 's' }] },
			{ id: 'go-obligations', label: 'Obaveze', href: '/obligations', combos: [{ after: 'g', key: 'o' }] },
			{ id: 'go-household', label: 'Domaćinstvo', href: '/household', combos: [{ after: 'g', key: 'd' }] },
			{ id: 'go-files', label: 'Datoteke', href: '/files', combos: [{ after: 'g', key: 'f' }] },
			{ id: 'go-admin', label: 'Administracija', href: '/admin', admin: true, combos: [{ after: 'g', key: 'a' }] },
			{ id: 'go-settings', label: 'Podešavanja', href: '/settings', combos: [{ key: ',', mod: true }, { after: 'g', key: 'e' }] }
		]
	},
	{
		id: 'list',
		title: 'Spisak troškova',
		shortcuts: [
			{ id: 'next', label: 'Sledeći trošak', combos: [{ key: 'j' }] },
			{ id: 'previous', label: 'Prethodni trošak', combos: [{ key: 'k' }] },
			{ id: 'open', label: 'Otvori izabrani trošak', combos: [{ key: 'enter' }] },
			{ id: 'bookmark-row', label: 'Obeleži izabrani trošak', combos: [{ key: 'm' }, { key: 'd', mod: true }] }
		]
	},
	{
		id: 'expense',
		title: 'Trošak',
		shortcuts: [
			{ id: 'bookmark', label: 'Obeleži', combos: [{ key: 'm' }, { key: 'd', mod: true }] },
			{ id: 'share', label: 'Podeli link', combos: [{ key: 'l' }] },
			{ id: 'print', label: 'Štampaj račun', combos: [{ key: 'p', mod: true }] },
			{ id: 'pdf', label: 'Sačuvaj PDF', combos: [{ key: 's', mod: true }] },
			{ id: 'split', label: 'Raspodeli račun', combos: [{ key: 'r' }] },
			{ id: 'plan', label: 'Plaćeno na rate', combos: [{ key: 'n' }] }
		]
	}
];

const byID = new Map(groups.flatMap((g) => g.shortcuts.map((s) => [s.id, s] as const)));

export const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);

type KeyEvent = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey'>;

/**
 * Whether the key press is the combo. mod is ⌘ on a Mac, Ctrl elsewhere.
 * Shift must match for letters; a sign (?, /) is whatever key gives it on
 * the keyboard's layout, with Shift or without.
 */
export function matchesCombo(e: KeyEvent, c: Combo, mac = isMac, before = ''): boolean {
	if ((c.after ?? '') !== before) return false;
	if (e.altKey || e.key.toLowerCase() !== c.key) return false;
	const mod = mac ? e.metaKey : e.ctrlKey;
	const other = mac ? e.ctrlKey : e.metaKey;
	if (!!c.mod !== mod || other) return false;
	return !/^[a-z]$/.test(c.key) || !!c.shift === e.shiftKey;
}

/** Whether the key press is the shortcut with this id. */
export function matches(e: KeyEvent, id: string, mac = isMac): boolean {
	return byID.get(id)?.combos.some((c) => matchesCombo(e, c, mac)) ?? false;
}

/** The keys that start a sequence (G). */
export const leaders = new Set(groups.flatMap((g) => g.shortcuts.flatMap((s) => s.combos.flatMap((c) => (c.after ? [c.after] : [])))));

/**
 * The page a menu shortcut goes to, for a key press after before (the
 * leader pressed just before it, or '' for none); undefined for none.
 */
export function destination(e: KeyEvent, before = '', admin = false, mac = isMac): string | undefined {
	const go = groups.find((g) => g.id === 'go')?.shortcuts ?? [];
	return go.find((s) => (admin || !s.admin) && s.combos.some((c) => matchesCombo(e, c, mac, before)))?.href;
}

/** Whether the key press goes to a field being typed in. */
export function typing(target: EventTarget | null): boolean {
	if (!(target instanceof HTMLElement)) return false;
	return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName);
}

/**
 * Whether page shortcuts should leave this key press alone: it is typed
 * into a field, already handled, or a dialog is open over the page.
 */
export function skip(e: KeyboardEvent): boolean {
	if (e.defaultPrevented || e.repeat || e.isComposing) return true;
	if (typeof document !== 'undefined' && document.querySelector('dialog[open]')) return true;
	return typing(e.target);
}

/**
 * Moves the focus to the next (1) or previous (-1) expense in the page's
 * list, from the one that has it; without one, to the first.
 */
export function moveRow(step: 1 | -1): boolean {
	const rows = [...document.querySelectorAll<HTMLAnchorElement>('a.expense')];
	if (!rows.length) return false;
	const at = rows.indexOf(document.activeElement as HTMLAnchorElement);
	const next = at < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, at + step));
	rows[next].focus({ preventScroll: true });
	rows[next].scrollIntoView({ block: 'nearest' });
	return true;
}

/** The keys of a combo as shown, e.g. ["Ctrl", "D"] or ["⌘", "D"]. */
export function keysOf(c: Combo, mac = isMac): string[] {
	const names: Record<string, string> = {
		enter: 'Enter',
		escape: 'Esc',
		'/': '/',
		'?': '?'
	};
	const keys: string[] = [];
	if (c.after) keys.push(c.after.toUpperCase());
	if (c.mod) keys.push(mac ? '⌘' : 'Ctrl');
	if (c.shift) keys.push('Shift');
	keys.push(names[c.key] ?? c.key.toUpperCase());
	return keys;
}

/** A shortcut's first combo as text, for a button's title: "Ctrl+D", "⌘D", "R". */
export function hint(id: string, mac = isMac): string {
	const c = byID.get(id)?.combos[0];
	if (!c) return '';
	if (c.after) return keysOf(c, mac).join(' ');
	return keysOf(c, mac).join(mac ? '' : '+');
}

/** A button's title with its shortcut: "Štampaj račun (Ctrl+P)". */
export function titled(title: string, id: string, mac = isMac): string {
	const h = hint(id, mac);
	return h ? `${title} (${h})` : title;
}
