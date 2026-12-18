// The guide for receipts whose QR code can't be read: the Tax
// Administration's portal finds a receipt by four values printed on it
// (its form is behind reCAPTCHA, so the user fills it in), and shows the
// receipt with its QR code again, which a screenshot brings back here.

/** The portal's form for checking a receipt by hand. */
export const verifyURL = 'https://suf.purs.gov.rs/verify';

/** The portal form's fields, in its order; a line's `field` points here. */
export const verifyFields = [
	{
		label: 'Brojač računa',
		hint: 'broj pre kose crte i posle nje; oznaku na kraju (ПП, ПР…) birate posebno'
	},
	{
		label: 'PFR broj računa',
		hint: 'sva tri dela, sa crticama'
	},
	{ label: 'PFR vreme', hint: 'datum, sati i minuti; sekunde se ne unose' },
	{ label: 'Ukupan iznos', hint: 'iznos računa' }
] as const;

/**
 * The example receipt's QR code. Not a receipt, so it doesn't import: a
 * phone's camera opens a song instead (Agnes Obel, "Fuel to Fire").
 * Error correction M, 33 modules a side; drawn once with the qrcode
 * package as one SVG path of dark runs, so the scan page doesn't load an
 * encoder. The test decodes it back.
 */
export const exampleQR = {
	url: 'https://www.youtube.com/watch?v=hqZGvkF00DI',
	size: 33,
	path: 'M0 0h7v1h-7zM8 0h2v1h-2zM11 0h3v1h-3zM15 0h1v1h-1zM18 0h1v1h-1zM23 0h1v1h-1zM26 0h7v1h-7zM0 1h1v1h-1zM6 1h1v1h-1zM9 1h6v1h-6zM18 1h2v1h-2zM26 1h1v1h-1zM32 1h1v1h-1zM0 2h1v1h-1zM2 2h3v1h-3zM6 2h1v1h-1zM9 2h1v1h-1zM12 2h1v1h-1zM14 2h6v1h-6zM21 2h1v1h-1zM23 2h1v1h-1zM26 2h1v1h-1zM28 2h3v1h-3zM32 2h1v1h-1zM0 3h1v1h-1zM2 3h3v1h-3zM6 3h1v1h-1zM8 3h4v1h-4zM16 3h2v1h-2zM21 3h2v1h-2zM26 3h1v1h-1zM28 3h3v1h-3zM32 3h1v1h-1zM0 4h1v1h-1zM2 4h3v1h-3zM6 4h1v1h-1zM8 4h4v1h-4zM16 4h2v1h-2zM19 4h1v1h-1zM21 4h2v1h-2zM26 4h1v1h-1zM28 4h3v1h-3zM32 4h1v1h-1zM0 5h1v1h-1zM6 5h1v1h-1zM8 5h5v1h-5zM15 5h1v1h-1zM17 5h1v1h-1zM20 5h5v1h-5zM26 5h1v1h-1zM32 5h1v1h-1zM0 6h7v1h-7zM8 6h1v1h-1zM10 6h1v1h-1zM12 6h1v1h-1zM14 6h1v1h-1zM16 6h1v1h-1zM18 6h1v1h-1zM20 6h1v1h-1zM22 6h1v1h-1zM24 6h1v1h-1zM26 6h7v1h-7zM8 7h1v1h-1zM14 7h1v1h-1zM17 7h5v1h-5zM24 7h1v1h-1zM0 8h1v1h-1zM4 8h1v1h-1zM6 8h3v1h-3zM10 8h3v1h-3zM15 8h1v1h-1zM17 8h1v1h-1zM20 8h4v1h-4zM25 8h5v1h-5zM32 8h1v1h-1zM0 9h2v1h-2zM4 9h2v1h-2zM7 9h1v1h-1zM9 9h3v1h-3zM15 9h4v1h-4zM21 9h3v1h-3zM25 9h1v1h-1zM29 9h2v1h-2zM2 10h1v1h-1zM4 10h6v1h-6zM13 10h3v1h-3zM18 10h1v1h-1zM23 10h1v1h-1zM25 10h1v1h-1zM29 10h1v1h-1zM31 10h1v1h-1zM1 11h2v1h-2zM4 11h1v1h-1zM7 11h1v1h-1zM10 11h1v1h-1zM12 11h2v1h-2zM16 11h1v1h-1zM19 11h2v1h-2zM22 11h1v1h-1zM24 11h1v1h-1zM26 11h1v1h-1zM2 12h5v1h-5zM8 12h3v1h-3zM12 12h2v1h-2zM16 12h1v1h-1zM22 12h5v1h-5zM29 12h1v1h-1zM31 12h1v1h-1zM0 13h2v1h-2zM4 13h2v1h-2zM7 13h2v1h-2zM10 13h3v1h-3zM14 13h1v1h-1zM17 13h4v1h-4zM24 13h1v1h-1zM27 13h1v1h-1zM30 13h1v1h-1zM2 14h5v1h-5zM10 14h3v1h-3zM14 14h2v1h-2zM17 14h2v1h-2zM20 14h2v1h-2zM23 14h4v1h-4zM31 14h1v1h-1zM0 15h3v1h-3zM4 15h1v1h-1zM8 15h1v1h-1zM10 15h2v1h-2zM13 15h6v1h-6zM21 15h1v1h-1zM23 15h1v1h-1zM25 15h3v1h-3zM0 16h2v1h-2zM3 16h4v1h-4zM8 16h2v1h-2zM12 16h1v1h-1zM17 16h8v1h-8zM26 16h1v1h-1zM28 16h4v1h-4zM1 17h1v1h-1zM5 17h1v1h-1zM7 17h2v1h-2zM10 17h1v1h-1zM13 17h1v1h-1zM15 17h2v1h-2zM18 17h1v1h-1zM20 17h1v1h-1zM22 17h3v1h-3zM29 17h3v1h-3zM1 18h3v1h-3zM5 18h3v1h-3zM9 18h2v1h-2zM12 18h2v1h-2zM15 18h3v1h-3zM20 18h5v1h-5zM27 18h1v1h-1zM29 18h1v1h-1zM31 18h1v1h-1zM0 19h3v1h-3zM7 19h1v1h-1zM12 19h1v1h-1zM15 19h1v1h-1zM17 19h2v1h-2zM20 19h2v1h-2zM24 19h1v1h-1zM27 19h1v1h-1zM31 19h1v1h-1zM1 20h2v1h-2zM5 20h4v1h-4zM10 20h3v1h-3zM18 20h3v1h-3zM24 20h3v1h-3zM28 20h2v1h-2zM0 21h1v1h-1zM3 21h1v1h-1zM5 21h1v1h-1zM7 21h1v1h-1zM16 21h2v1h-2zM19 21h1v1h-1zM22 21h1v1h-1zM27 21h1v1h-1zM31 21h1v1h-1zM4 22h3v1h-3zM14 22h1v1h-1zM16 22h1v1h-1zM18 22h2v1h-2zM21 22h1v1h-1zM23 22h1v1h-1zM25 22h1v1h-1zM27 22h1v1h-1zM29 22h3v1h-3zM2 23h4v1h-4zM8 23h1v1h-1zM10 23h1v1h-1zM13 23h1v1h-1zM17 23h10v1h-10zM28 23h1v1h-1zM31 23h2v1h-2zM0 24h2v1h-2zM4 24h1v1h-1zM6 24h1v1h-1zM10 24h2v1h-2zM13 24h5v1h-5zM20 24h3v1h-3zM24 24h5v1h-5zM30 24h2v1h-2zM8 25h1v1h-1zM10 25h2v1h-2zM13 25h5v1h-5zM21 25h4v1h-4zM28 25h1v1h-1zM30 25h1v1h-1zM0 26h7v1h-7zM8 26h3v1h-3zM13 26h1v1h-1zM15 26h1v1h-1zM18 26h1v1h-1zM24 26h1v1h-1zM26 26h1v1h-1zM28 26h2v1h-2zM0 27h1v1h-1zM6 27h1v1h-1zM9 27h1v1h-1zM11 27h1v1h-1zM14 27h3v1h-3zM19 27h1v1h-1zM22 27h1v1h-1zM24 27h1v1h-1zM28 27h1v1h-1zM32 27h1v1h-1zM0 28h1v1h-1zM2 28h3v1h-3zM6 28h1v1h-1zM8 28h1v1h-1zM10 28h2v1h-2zM13 28h2v1h-2zM16 28h1v1h-1zM19 28h1v1h-1zM22 28h1v1h-1zM24 28h6v1h-6zM32 28h1v1h-1zM0 29h1v1h-1zM2 29h3v1h-3zM6 29h1v1h-1zM9 29h1v1h-1zM12 29h2v1h-2zM18 29h3v1h-3zM23 29h1v1h-1zM26 29h6v1h-6zM0 30h1v1h-1zM2 30h3v1h-3zM6 30h1v1h-1zM9 30h1v1h-1zM14 30h2v1h-2zM18 30h1v1h-1zM20 30h2v1h-2zM25 30h4v1h-4zM30 30h1v1h-1zM0 31h1v1h-1zM6 31h1v1h-1zM11 31h1v1h-1zM13 31h1v1h-1zM15 31h4v1h-4zM21 31h1v1h-1zM23 31h1v1h-1zM0 32h7v1h-7zM8 32h1v1h-1zM10 32h2v1h-2zM17 32h1v1h-1zM19 32h8v1h-8zM29 32h1v1h-1zM32 32h1v1h-1z'
} as const;

export type ReceiptLine = { text: string; field?: 1 | 2 | 3 | 4 } | { qr: true };

/**
 * A made-up receipt laid out as a till prints one (40 columns, from a
 * real receipt's journal), with the lines the form asks for marked.
 */
export const exampleReceipt: ReceiptLine[] = [
	{ text: '============ ФИСКАЛНИ РАЧУН ============' },
	{ text: '               100000001' },
	{ text: '         ПРОДАВНИЦА ПРИМЕР ДОО' },
	{ text: '        1000001-Продавница бр. 1' },
	{ text: '            ПРИМЕРНА УЛИЦА 1' },
	{ text: '                Београд' },
	{ text: 'Касир:                                 7' },
	{ text: 'ЕСИР број:                     123/1.0.0' },
	{ text: '-------------ПРОМЕТ ПРОДАЈА-------------' },
	{ text: 'Артикли' },
	{ text: '========================================' },
	{ text: 'Назив   Цена         Кол.         Укупно' },
	{ text: 'Hleb beli 500g/KOM (Е)' },
	{ text: '        89,99          1           89,99' },
	{ text: 'Mleko 2,8% 1l/KOM (Е)' },
	{ text: '       139,99          2          279,98' },
	{ text: '----------------------------------------' },
	{ text: 'Укупан износ:                     369,97', field: 4 },
	{ text: 'Платна картица:                   369,97' },
	{ text: '========================================' },
	{ text: 'Ознака       Име      Стопа        Порез' },
	{ text: 'Е           П-ПДВ   10,00%         33,63' },
	{ text: '----------------------------------------' },
	{ text: 'Укупан износ пореза:               33,63' },
	{ text: '========================================' },
	{ text: 'ПФР време:          18.12.2026. 10:15:42', field: 3 },
	{ text: 'ПФР број рачуна:  ABCD1234-ABCD1234-1234', field: 2 },
	{ text: 'Бројач рачуна:               1200/1234ПП', field: 1 },
	{ text: '========================================' },
	{ qr: true },
	{ text: '======== КРАЈ ФИСКАЛНОГ РАЧУНА =========' }
];
