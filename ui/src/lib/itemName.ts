// Item names as tills print them carry the shop's own code and unit:
// "Kefir 2,8%, 1kg/KOM/0209361", "Domaći kupus, rinfuz/0082955",
// "Bela kesa treger.Maxi 2025/KOM", "MMM GN PAISAJES PJ    37941249703 /
// komad". Phones show the name without it, and the unit with the
// quantity; the name and code together are the name as printed.
import { moneyParts, quantity } from './format.ts';

export interface ItemName {
	/** The name without the code. */
	name: string;
	/** What followed it, spaces included: name + code is the printed name. */
	code: string;
	/** The unit the code gives ("kom", "kg", "l"), or ''. */
	unit: string;
}

const UNITS: Record<string, string> = { kom: 'kom', komad: 'kom', kos: 'kom', kg: 'kg', l: 'l', lit: 'l', m: 'm' };

const unitOf = (u = '') => UNITS[u.toLowerCase().replace(/\.$/, '')] ?? '';

// "/KOM/0209361", "/0082955" (codes of five digits or more, so "11/2026" stays), a unit alone
// at the end ("/KOM"), or "   37941249703 / komad" after a run of spaces.
const CODE = /(\s*\/(?:([A-Za-z]{1,5}\.?)\/)?\d{5,}|\s*\/((?:KOM|KOMAD|KOS|KG|LIT|L|kom|komad|kos|kg|lit|l)\.?)|\s{2,}\d{6,}\s*\/\s*(\p{L}{1,6}))\s*$/u;

/** name split into what people read and the till's code. */
export function splitName(name: string): ItemName {
	const m = CODE.exec(name);
	if (!m || m.index === 0 || !name.slice(0, m.index).trim()) return { name, code: '', unit: '' };

	return { name: name.slice(0, m.index), code: name.slice(m.index), unit: unitOf(m[2] ?? m[3] ?? m[4]) };
}

/**
 * The quantity as phones show it: with its unit ("1 kom", "2,418 kg"),
 * and the unit price when it isn't one ("2 kom × 112,99").
 */
export function quantityText(milli: number, total: number, currency: string, unit: string): string {
	const q = unit ? `${quantity(milli)} ${unit}` : `${quantity(milli)} ×`;
	if (milli === 1000 || milli <= 0) return q;

	// The amount beside it already names the currency.
	const each = moneyParts(Math.round((total * 1000) / milli), currency).number;

	return unit ? `${q} × ${each}` : `${q} ${each}`;
}
