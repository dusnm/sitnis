// The guide for receipts whose QR code can't be read: the Tax
// Administration's portal finds a receipt by four values printed on it
// (its form is behind reCAPTCHA, so the user fills it in), and shows the
// receipt with its QR code again, which a screenshot brings back here.

/** The portal's form for checking a receipt by hand. */
export const verifyURL = "https://suf.purs.gov.rs/verify";

/** The portal form's fields, in its order; a line's `field` points here. */
export const verifyFields = [
  {
    label: "Brojač računa",
    hint: "broj pre kose crte i posle nje; oznaku na kraju (ПП, ПР…) birate posebno",
  },
  {
    label: "PFR broj računa",
    hint: "ume da se prelomi u dva reda: prepišite ga celog",
  },
  { label: "PFR vreme", hint: "datum i vreme tačno kako su odštampani" },
  { label: "Ukupan iznos", hint: "iznos računa" },
] as const;

export type ReceiptLine =
  { text: string; field?: 1 | 2 | 3 | 4 } | { qr: true };

/**
 * A made-up receipt laid out as a till prints one (40 columns, from a
 * real receipt's journal), with the lines the form asks for marked.
 */
export const exampleReceipt: ReceiptLine[] = [
  { text: "============ ФИСКАЛНИ РАЧУН ============" },
  { text: "               100000001" },
  { text: "         ПРОДАВНИЦА ПРИМЕР ДОО" },
  { text: "        1000001-Продавница бр. 1" },
  { text: "            ПРИМЕРНА УЛИЦА 1" },
  { text: "                Београд" },
  { text: "Касир:                                 7" },
  { text: "ЕСИР број:                     123/1.0.0" },
  { text: "-------------ПРОМЕТ ПРОДАЈА-------------" },
  { text: "Артикли" },
  { text: "========================================" },
  { text: "Назив   Цена         Кол.         Укупно" },
  { text: "Hleb beli 500g/KOM (Е)" },
  { text: "        89,99          1           89,99" },
  { text: "Mleko 2,8% 1l/KOM (Е)" },
  { text: "       139,99          2          279,98" },
  { text: "----------------------------------------" },
  { text: "Укупан износ:                     369,97", field: 4 },
  { text: "Платна картица:                   369,97" },
  { text: "========================================" },
  { text: "Ознака       Име      Стопа        Порез" },
  { text: "Е           П-ПДВ   10,00%         33,63" },
  { text: "----------------------------------------" },
  { text: "Укупан износ пореза:               33,63" },
  { text: "========================================" },
  { text: "ПФР време:          18.12.2026. 10:15:42", field: 3 },
  { text: "ПФР број рачуна: ABCD1234-ABCD1234-12345", field: 2 },
  { text: "6", field: 2 },
  { text: "Бројач рачуна:             1234/123456ПП", field: 1 },
  { text: "========================================" },
  { qr: true },
  { text: "======== КРАЈ ФИСКАЛНОГ РАЧУНА =========" },
];
