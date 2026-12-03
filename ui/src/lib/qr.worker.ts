/// <reference lib="webworker" />

// Decodes QR codes off the page's thread (see qr.decode.ts): qr.ts sends
// pixels, the answer is the code's text or null.

import { decodeRGBA } from './qr.decode';

/** A request: RGBA pixels to decode, answered with the same id. */
export interface Request {
	id: number;
	data: ArrayBuffer;
	width: number;
	height: number;
}

/** The answer: the code's text, or null when none was found. */
export interface Response {
	id: number;
	text: string | null;
	error?: string;
}

self.onmessage = async (e: MessageEvent<Request>) => {
	const { id, data, width, height } = e.data;
	try {
		postMessage({ id, text: await decodeRGBA(new Uint8ClampedArray(data), width, height) } satisfies Response);
	} catch (err) {
		postMessage({ id, text: null, error: String(err) } satisfies Response);
	}
};
