// The vocative of Serbian first names, for greetings ("Dobro došli,
// Dušane"). Latin or Cyrillic in, the same script out.
//
// Ported from vokativ-js 3.3.0 (https://github.com/vuk/vokativ-js), itself
// a port of Nemanja Avramović's PHP Vokativ
// (https://github.com/avramovic/Vokativ): the same exceptions and suffix
// rules, in the same order, without its dependencies.
//
//   The MIT License (MIT)
//   Copyright (c) 2016 Vuk Stankovic
//
//   Permission is hereby granted, free of charge, to any person obtaining a
//   copy of this software and associated documentation files (the
//   "Software"), to deal in the Software without restriction, including
//   without limitation the rights to use, copy, modify, merge, publish,
//   distribute, sublicense, and/or sell copies of the Software, and to
//   permit persons to whom the Software is furnished to do so, subject to
//   the following conditions:
//
//   The above copyright notice and this permission notice shall be included
//   in all copies or substantial portions of the Software.
//
//   THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS
//   OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
//   MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
//   IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
//   CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
//   TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
//   SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

// Names the rules get wrong, or that need no change.
const UNCHANGED = `
	ŽARKO ALEKSA ALEKSANDRA ANA BILJANA BORIVOJE BRANKO DARKO DIMITRIJE ĐORĐE DRAGANA DRAGO GOJKO GORDANA
	JASMINA JELENA KATARINA LJILJANA LJUBIŠA MARIJANA MARINA MARKO MIHAILO MIHAJLO MILE MILENA MILOJKO MIRKO
	MOMČILO NEBOJŠA NEMANJA OSTOJA PAVLE RASTKO SANJA SLAĐAN SLAĐANA SNEŽANA SONJA STOJANKA SVETLANA TANJA
	TATJANA VERA VESNA ZORANA SLAVKO RADOJE BOŠKO VIDOJE STANKO STANOJE ZOKI NATAŠA NATALIJA TIJANA LUKA STAŠA
	ANKA ANDA BRANISLAVA BRATISLAVA VARVARA VOJISLAVA VEROSLAVA VIŠESLAVA DRAGOSLAVA ELEONORA ŽIVOSLAVA
	ZORISLAVA ISIDORA IVKA JAGODA KRUNOSLAVA LEPOSAVA LEONIDA LEONORA LJEPOSAVA MATEJA MATEJ MILEVA MILESA
	MELISA MIROSLAVA MIROSAVA NINOSLAVA NEGOSAVA OLJA PETRA PRVOSLAVA ROKSANDA SRBISLAVA SVETISLAVA STANISLAVA
	SIMONIDA ŠPIRO TAMARA TEODORA TODORA HRANISLAVA
`;

const EXCEPTIONS: Record<string, string> = {
	ALEKSANDAR: 'ALEKSANDRE',
	BOBAN: 'BOBANE',
	BOGOLJUB: 'BOGOLJUBE',
	BOJAN: 'BOJANE',
	BORIS: 'BORISE',
	BORISLAV: 'BORISLAVE',
	DRAGAN: 'DRAGANE',
	DRAGICA: 'DRAGICE',
	DRAGOLJUB: 'DRAGOLJUBE',
	DRAGOMIR: 'DRAGOMIRE',
	DRAGOSLAV: 'DRAGOSLAVE',
	DUŠAN: 'DUŠANE',
	DUŠICA: 'DUŠICE',
	FAHRUDIN: 'FAHRUDINE',
	FARUK: 'FARUČE',
	FILIP: 'FILIPE',
	GORAN: 'GORANE',
	IVAN: 'IVANE',
	IVICA: 'IVICE',
	JOVAN: 'JOVANE',
	JOVICA: 'JOVICE',
	JUGOSLAV: 'JUGOSLAVE',
	LJUBICA: 'LJUBICE',
	MAJA: 'MAJO',
	MARICA: 'MARICE',
	MILADIN: 'MILADINE',
	MILAN: 'MILANE',
	MILICA: 'MILICE',
	MILOŠ: 'MILOŠE',
	MILOMIR: 'MILOMIRE',
	MIODRAG: 'MIODRAŽE',
	MIROLJUB: 'MIROLJUBE',
	MOMIR: 'MOMIRE',
	MUHAMED: 'MUHAMEDE',
	NENAD: 'NENADE',
	OSMAN: 'OSMANE',
	PETAR: 'PETRE',
	PREDRAG: 'PREDRAŽE',
	RADOJICA: 'RADOJICE',
	RADOMIR: 'RADOMIRE',
	RADOSLAV: 'RADOSLAVE',
	SENAD: 'SENADE',
	SLAVICA: 'SLAVICE',
	SLOBODAN: 'SLOBODANE',
	SRBOLJUB: 'SRBOLJUBE',
	SRĐAN: 'SRĐANE',
	STOJAN: 'STOJANE',
	TOMISLAV: 'TOMISLAVE',
	VLADIMIR: 'VLADIMIRE',
	VLADISLAV: 'VLADISLAVE',
	VOJIN: 'VOJINE',
	VOJISLAV: 'VOJISLAVE',
	VOJKAN: 'VOJKANE',
	VUK: 'VUČE',
	ZORAN: 'ZORANE',
	MILUTIN: 'MILUTINE',
	DOBRICA: 'DOBRICE',
	MILOJICA: 'MILOJICE',
	BOŽIDAR: 'BOŽIDARE',
	MIĆA: 'MIĆO',
	PERA: 'PERO',
	BORA: 'BORO',
	BOGDAN: 'BOGDANE',
	MITAR: 'MITRE',
	PAJA: 'PAJO',
	SRBA: 'SRBO',
	DESIMIR: 'DESIMIRE',
	NATA: 'NATO',
	DAMJAN: 'DAMJANE',
	BRANISLAV: 'BRANISLAVE',
	ACA: 'ACO',
	RATAR: 'RATARE',
	PECA: 'PECO',
	JELA: 'JELO',
	CECA: 'CECO',
	MICA: 'MICO',
	AVRAM: 'AVRAME',
	BLAŽA: 'BLAŽO',
	GAVRA: 'GAVRO',
	GAGA: 'GAGO',
	DOSITEJ: 'DOSITEJU',
	ĐURA: 'ĐURO',
	ZAGA: 'ZAGO',
	ZLATA: 'ZLATO',
	JANA: 'JANO',
	JEVTA: 'JEVTO',
	KRSTA: 'KRSTO',
	KRUNA: 'KRUNO',
	LAZA: 'LAZO',
	MATA: 'MATO',
	MOŠA: 'MOŠO',
	MIRA: 'MIRO',
	RUŽA: 'RUŽO',
	STAVRA: 'STAVRO',
	SIMA: 'SIMO',
	STANA: 'STANO',
	SPIRA: 'SPIRO',
	ŠPIRA: 'ŠPIRO',
	SPIRIDON: 'SPIRIDONE',
	TOMA: 'TOMO',
	TOMICA: 'TOMICE',
	TOŠA: 'TOŠO',
	CANA: 'CANO',
	ĆIRA: 'ĆIRO',
	CVETA: 'CVETO',
	ŠANA: 'ŠANO',
};

const DICTIONARY = new Map<string, string>([
	...UNCHANGED.split(/\s+/)
		.filter(Boolean)
		.map((n): [string, string] => [n, n]),
	...Object.entries(EXCEPTIONS)
]);

// Suffix rules, first match wins: names ending in `end` (and longer than
// `longer`) drop `drop` letters and gain `add`.
const RULES: { end: string; drop: number; add: string; longer?: number; not?: string[] }[] = [
	{ end: 'TAR', drop: 2, add: 'RE' }, // Petar
	{ end: 'DAR', drop: 2, add: 'RE' }, // Aleksandar
	{ end: 'ICA', drop: 2, add: 'CE', longer: 4 }, // Milica, not Mica
	{ end: 'CA', drop: 2, add: 'CO' }, // Ceca
	{ end: 'SA', drop: 2, add: 'SO' }, // Persa
	{ end: 'OLAC', drop: 4, add: 'OČE' },
	{ end: 'ALAC', drop: 4, add: 'ALČE' },
	{ end: 'ILAC', drop: 4, add: 'IOČE' },
	{ end: 'ELAC', drop: 4, add: 'EOČE' },
	{ end: 'SAC', drop: 3, add: 'ŠČE' },
	{ end: 'RAC', drop: 2, add: 'AČE' },
	{ end: 'VAC', drop: 3, add: 'VČE' },
	{ end: 'ANJ', drop: 3, add: 'NJU' },
	{ end: 'GA', drop: 2, add: 'GO' }, // Gaga
	{ end: 'ER', drop: 0, add: 'U' },
	{ end: 'KA', drop: 0, add: '', longer: 4 }, // Milka, not Raka
	{ end: 'JA', drop: 2, add: 'JO', not: ['IJA', 'DJA', 'NJA'] }, // Maja, not Marija, Pedja, Sanja
	{ end: 'VA', drop: 1, add: 'O' }, // Sava
	{ end: 'DA', drop: 1, add: 'O' },
	{ end: 'BA', drop: 1, add: 'O' }, // Sloba
	{ end: 'KA', drop: 1, add: 'O' }, // Raka
	{ end: 'ARA', drop: 2, add: 'RO' },
	{ end: 'ERA', drop: 2, add: 'RO' },
	{ end: 'ORA', drop: 2, add: 'RO' }, // Bora
	{ end: 'K', drop: 1, add: 'ČE' }, // Vuk
	{ end: 'G', drop: 1, add: 'ŽE' }, // Predrag
	...['Ć', 'Đ', 'Č', 'DŽ', 'Š', 'Ž', 'LJ', 'NJ', 'J'].map((end) => ({ end, drop: 0, add: 'U' })), // Miloš, Nikolaj
	...['A', 'O', 'E', 'I'].map((end) => ({ end, drop: 0, add: '' })) // Vanja, Marko, Mile, Miki
];

const CYRILLIC: Record<string, string> = {
	а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', ђ: 'đ', е: 'e', ж: 'ž', з: 'z', и: 'i', ј: 'j', к: 'k', л: 'l', љ: 'lj',
	м: 'm', н: 'n', њ: 'nj', о: 'o', п: 'p', р: 'r', с: 's', т: 't', ћ: 'ć', у: 'u', ф: 'f', х: 'h', ц: 'c', ч: 'č',
	џ: 'dž', ш: 'š'
};

// Latin to Cyrillic, digraphs first.
const LATIN = Object.entries(CYRILLIC)
	.map(([c, l]) => [l, c] as const)
	.sort((a, b) => b[0].length - a[0].length);

const toLatin = (s: string) => [...s].map((ch) => CYRILLIC[ch] ?? ch).join('');

function toCyrillic(s: string): string {
	let out = '';
	for (let i = 0; i < s.length; ) {
		const hit = LATIN.find(([l]) => s.startsWith(l, i));
		out += hit ? hit[1] : s[i];
		i += hit ? hit[0].length : 1;
	}
	return out;
}

const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1).toLowerCase();

/** The vocative of a first name, in its own script: "Dušan" → "Dušane", "Вук" → "Вуче". */
export function vocative(name: string): string {
	const trimmed = name.trim();
	if (!trimmed) return '';
	const cyrillic = /[\u0400-\u04FF]/.test(trimmed);
	const n = toLatin(trimmed.toLowerCase()).toUpperCase();

	let v = DICTIONARY.get(n);
	if (v === undefined) {
		const rule = RULES.find((r) => n.endsWith(r.end) && n.length > (r.longer ?? 0) && !r.not?.some((x) => n.endsWith(x)));
		v = rule ? n.slice(0, n.length - rule.drop) + rule.add : n + 'E';
	}

	const out = capitalize(v.toLowerCase());
	return cyrillic ? capitalize(toCyrillic(out.toLowerCase())) : out;
}
