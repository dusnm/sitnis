// How the charts are drawn, chosen with their switches and kept on this
// device (localStorage): spending over time as bars or a line (Početna's
// and Statistika's, one choice for both), and where the money goes as a
// stacked bar or a pie.

const LINE = 'sitnis.chart-line';
const PIE = 'sitnis.chart-pie';

function stored(key: string): boolean {
	try {
		return localStorage.getItem(key) === '1';
	} catch {
		return false;
	}
}

function store(key: string, on: boolean) {
	try {
		if (on) localStorage.setItem(key, '1');
		else localStorage.removeItem(key);
	} catch {
		// Private mode: the switch still works until the page reloads.
	}
}

const browser = typeof localStorage !== 'undefined';

export const chart = $state({ line: browser && stored(LINE), pie: browser && stored(PIE) });

/** Draws spending over time as a line (true) or as bars. */
export function showLine(on: boolean) {
	chart.line = on;
	store(LINE, on);
}

/** Draws where the money goes as a pie (true) or as a stacked bar. */
export function showPie(on: boolean) {
	chart.pie = on;
	store(PIE, on);
}
