// Decodes QR codes with ZXing (zxing-wasm: ZXing-C++ compiled to
// WebAssembly). The app runs this in qr.worker.ts, off the page's thread;
// tests call it directly. The .wasm file is bundled with the app, never
// fetched from a CDN, so it works offline and under the app's CSP.

import { prepareZXingModule, readBarcodes, type ReaderOptions } from 'zxing-wasm/reader';
import bundledWasm from 'zxing-wasm/reader/zxing_reader.wasm?url';

prepareZXingModule({
	overrides: { locateFile: (path: string, prefix: string) => (path.endsWith('.wasm') ? bundledWasm : prefix + path) }
});

/** Loads the decoder from these bytes instead of fetching the bundled file (tests, in Node). */
export function useWasmBinary(bytes: Uint8Array<ArrayBuffer>) {
	prepareZXingModule({ overrides: { wasmBinary: bytes.buffer } });
}

// Receipts and payment slips print dark codes on light paper, so inverted
// codes aren't searched for; tryHarder stays on (the default) for dense,
// crumpled or tilted receipt codes.
const options: ReaderOptions = { formats: ['QRCode'], maxNumberOfSymbols: 1, tryInvert: false };

/** The text of the QR code in RGBA pixels; null when there is none. */
export async function decodeRGBA(data: Uint8ClampedArray<ArrayBuffer>, width: number, height: number): Promise<string | null> {
	// zxing-wasm reads any { data, width, height }, so this also runs where
	// there's no ImageData class (Node, in tests).
	const found = await readBarcodes({ data, width, height } as ImageData, options);

	return found.find((r) => r.isValid && r.text)?.text ?? null;
}
