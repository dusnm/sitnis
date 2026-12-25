// Shops' pictures as blob: URLs, like subscription icons and profile
// photos: they need the session token, which an <img> can't send. One
// fetch per shop and version, however many rows show it. A
// subscription's charges show the subscription's own icon.
import { get } from './api';
import { iconURL } from './subscriptions';
import type { ShopLogo } from './types';

const logos = new Map<string, { version: string; url: Promise<string | null> }>();

/** A blob: URL for the shop's picture, or null when it can't be had. */
export function logoURL(logo: ShopLogo | undefined): Promise<string | null> {
	if (!logo) return Promise.resolve(null);
	if (logo.kind === 'subscription') return iconURL(logo.id, logo.version);

	const hit = logos.get(logo.id);
	if (hit?.version === logo.version) return hit.url;

	hit?.url.then((u) => u && URL.revokeObjectURL(u));

	const url = get<Blob>(`/shop-logos/${encodeURIComponent(logo.id)}`, { blob: true, query: { v: logo.version } })
		.then(({ data }) => URL.createObjectURL(data))
		.catch(() => null);
	logos.set(logo.id, { version: logo.version, url });

	return url;
}
