// See https://svelte.dev/docs/kit/types#app.d.ts
declare global {
	namespace App {
		interface PageState {
			/** What the Pretraga page's field held, for Back to it. */
			searchQuery?: string;
		}
	}
}

export {};
