// An item's price history (GET /items/{id}/prices): what the household
// paid for the product over time, purchase by purchase, newest first.
import type { ItemDetails } from './types.ts';

/** One receipt's lines of the product, added up. */
export interface Purchase {
	/** The first of those lines. */
	item_id: string;
	expense_id: string;
	owner_id: string;
	issued_at: string;
	currency: string;
	merchant: { name: string; tax_id?: string; location?: string };
	quantity_milli: number;
	total: number;
	/** The line total over its quantity: per piece, or per kg or litre. */
	unit_price: number;
	/** That of the purchase before it in the same currency. */
	previous_unit_price?: number;
}

export interface PriceHistory {
	item: ItemDetails;
	/** Matched by barcode too, in any shop. */
	by_barcode: boolean;
	purchases: Purchase[];
}

export interface PriceSummary {
	currency: string;
	count: number;
	latest: Purchase;
	lowest: Purchase;
	highest: Purchase;
	/** From the first purchase to the latest, in percent; null with one. */
	overall: number | null;
}

/** Change from previous to current in percent, to one decimal; null without a base. */
export function priceChange(current: number, previous?: number): number | null {
	if (previous === undefined || previous <= 0) return null;
	return Math.round(((current - previous) / previous) * 1000) / 10;
}

const pct = new Intl.NumberFormat('sr-Latn-RS', { maximumFractionDigits: 1 });

/** "+5,3%", "−2%" or "bez promene". */
export function changeText(p: number): string {
	if (p === 0) return 'bez promene';
	return `${p > 0 ? '+' : '−'}${pct.format(Math.abs(p))}%`;
}

/**
 * The purchases in currency (the item's), summed up: the latest, the
 * cheapest and the dearest (the later of equal ones), and the change since
 * the first. Null when there are none.
 */
export function summarize(purchases: Purchase[], currency: string): PriceSummary | null {
	const list = purchases.filter((p) => p.currency === currency);
	if (list.length === 0) return null;

	let lowest = list[0];
	let highest = list[0];
	for (const p of list) {
		if (p.unit_price < lowest.unit_price) lowest = p;
		if (p.unit_price > highest.unit_price) highest = p;
	}

	const first = list[list.length - 1];

	return {
		currency,
		count: list.length,
		latest: list[0],
		lowest,
		highest,
		overall: list.length > 1 ? priceChange(list[0].unit_price, first.unit_price) : null
	};
}
