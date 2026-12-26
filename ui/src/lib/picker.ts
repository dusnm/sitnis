// The logic of the app's dropdown (Picker.svelte): its choices, finding
// them by typing, and moving through them with the keys. Kept apart from
// the component so it can be tested on its own.

export interface PickOption {
	value: string;
	label: string;
	/** The heading it is listed under; consecutive choices share one. */
	group?: string;
	/** A colour dot before the label (a category's or a group's). */
	color?: string;
	/** Listed, but can't be picked (e.g. "Izaberite člana"). */
	disabled?: boolean;
}

/** A choice that matches what's typed, and where in its label. */
export interface Match {
	option: PickOption;
	/** [start, end) ranges of the label to highlight. */
	marks: [number, number][];
}

const LETTERS: Record<string, string> = { đ: 'dj', ð: 'dj', ł: 'l' };

/**
 * Lower case, without diacritics, so "č", "ć" and "c" read the same and
 * "đ" reads as "dj": how Serbian is typed on a keyboard without them.
 * map[i] is the index in s of folded character i, for highlighting.
 */
export function fold(s: string): { text: string; map: number[] } {
	let text = '';
	const map: number[] = [];
	for (let i = 0; i < s.length; i++) {
		const lower = s[i]!.toLocaleLowerCase('sr');
		const plain = LETTERS[lower] ?? lower.normalize('NFD').replace(/\p{M}/gu, '');
		for (const ch of plain) {
			text += ch;
			map.push(i);
		}
	}
	return { text, map };
}

const isWordStart = (text: string, i: number) => i === 0 || !/[\p{L}\p{N}]/u.test(text[i - 1]!);

/**
 * The choices whose label has every typed word at the start of one of its
 * words ("mle" and "jaja" both find "Mleko, mlečni i mešoviti proizvodi,
 * jaja"), in their order. Nothing typed: all of them, unmarked.
 */
export function matches(options: PickOption[], query: string): Match[] {
	const words = fold(query.trim()).text.split(/\s+/).filter(Boolean);
	if (!words.length) return options.map((option) => ({ option, marks: [] }));

	const out: Match[] = [];
	for (const option of options) {
		const { text, map } = fold(option.label);
		const marks: [number, number][] = [];
		const found = words.every((w) => {
			for (let at = text.indexOf(w); at !== -1; at = text.indexOf(w, at + 1)) {
				if (isWordStart(text, at)) {
					marks.push([map[at]!, map[at + w.length - 1]! + 1]);
					return true;
				}
			}
			return false;
		});
		if (found) out.push({ option, marks: merge(marks) });
	}
	return out;
}

function merge(marks: [number, number][]): [number, number][] {
	const sorted = [...marks].sort((a, b) => a[0] - b[0]);
	const out: [number, number][] = [];
	for (const m of sorted) {
		const last = out.at(-1);
		if (last && m[0] <= last[1]) last[1] = Math.max(last[1], m[1]);
		else out.push([...m]);
	}
	return out;
}

/** The label cut into plain and highlighted parts, in order. */
export function parts(label: string, marks: [number, number][]): { text: string; mark: boolean }[] {
	const out: { text: string; mark: boolean }[] = [];
	let at = 0;
	for (const [from, to] of marks) {
		if (from > at) out.push({ text: label.slice(at, from), mark: false });
		out.push({ text: label.slice(from, to), mark: true });
		at = to;
	}
	if (at < label.length) out.push({ text: label.slice(at), mark: false });
	return out;
}

/**
 * The index the keys move to from `from` among `list`, skipping choices
 * that can't be picked: step 1 or -1 (the arrows), a page (PageUp and
 * PageDown), or to either end (Home, End). It stops at the ends, as a
 * native list does; -1 when nothing can be picked.
 */
export function step(list: { option: PickOption }[], from: number, by: number | 'first' | 'last'): number {
	const ok = (i: number) => i >= 0 && i < list.length && !list[i]!.option.disabled;
	if (by === 'first' || by === 'last') {
		const dir = by === 'first' ? 1 : -1;
		for (let i = by === 'first' ? 0 : list.length - 1; i >= 0 && i < list.length; i += dir) if (ok(i)) return i;
		return -1;
	}
	const dir = Math.sign(by) || 1;
	let target = Math.min(list.length - 1, Math.max(0, from + by));
	// Land on the nearest one that can be picked, going on, then back.
	for (let i = target; i >= 0 && i < list.length; i += dir) if (ok(i)) return i;
	for (let i = target - dir; i >= 0 && i < list.length; i -= dir) if (ok(i)) return i;
	return ok(from) ? from : -1;
}

/**
 * Jump by typing where there's no search box, as a native list does: the
 * next choice after `from` whose label starts with the letters typed so
 * far, wrapping round. A repeated single letter cycles through the
 * choices that start with it.
 */
export function typeahead(list: { option: PickOption }[], from: number, typed: string): number {
	const q = fold(typed).text;
	if (!q) return from;
	const same = [...q].every((c) => c === q[0]);
	const prefix = same && q.length > 1 ? q[0]! : q;
	const startAt = same || q.length === 1 ? from + 1 : from;
	for (let k = 0; k < list.length; k++) {
		const i = (startAt + k + list.length) % list.length;
		const o = list[i]!.option;
		if (!o.disabled && fold(o.label).text.startsWith(prefix)) return i;
	}
	return from;
}
