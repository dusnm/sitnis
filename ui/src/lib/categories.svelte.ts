// The household's categories, loaded once and shared by the screens.

import { get } from './api';
import { categoryColor } from './colors';
import type { Category } from './types';

export const categories = $state({ list: [] as Category[], loaded: false });

let loading: Promise<Category[]> | null = null;

export function loadCategories(force = false): Promise<Category[]> {
	if (categories.loaded && !force) return Promise.resolve(categories.list);
	loading ??= get<Category[]>('/categories')
		.then(({ data }) => {
			categories.list = data;
			categories.loaded = true;
			return data;
		})
		.finally(() => (loading = null));

	return loading;
}

export function resetCategories() {
	categories.list = [];
	categories.loaded = false;
}

/** The colour of the household category with this ID (lib/colors.ts); grey for none. */
export function colorOf(id: string | null | undefined): string {
	if (!id) return categoryColor(null);
	return categoryColor(categories.list.find((c) => c.id === id) ?? { id });
}
