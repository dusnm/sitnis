// The household's categories and their groups, loaded once and shared by
// the screens.

import { get } from './api';
import { categoryColor, groupColor } from './colors';
import type { Category, CategoryGroup } from './types';

export const categories = $state({ list: [] as Category[], groups: [] as CategoryGroup[], loaded: false });

let loading: Promise<Category[]> | null = null;

export function loadCategories(force = false): Promise<Category[]> {
	if (categories.loaded && !force) return Promise.resolve(categories.list);
	loading ??= Promise.all([
		get<Category[]>('/categories'),
		// An older server has no groups; colours then follow the defaults.
		get<CategoryGroup[]>('/category-groups').catch(() => ({ data: [] as CategoryGroup[] }))
	])
		.then(([{ data }, { data: groups }]) => {
			categories.list = data;
			categories.groups = groups;
			categories.loaded = true;
			return data;
		})
		.finally(() => (loading = null));

	return loading;
}

export function resetCategories() {
	categories.list = [];
	categories.groups = [];
	categories.loaded = false;
}

/** The household's group with this ID. */
export const groupOf = (id: string | null | undefined) => (id ? categories.groups.find((g) => g.id === id) : undefined);

/** The colour of the household category with this ID: its group's (lib/colors.ts); grey for none. */
export function colorOf(id: string | null | undefined): string {
	if (!id) return categoryColor(null);
	const c = categories.list.find((c) => c.id === id) ?? { id };
	return categoryColor(c, groupOf((c as Category).group_id));
}

/** The colour of the household group with this ID; grey for none. */
export const groupColorOf = (id: string | null | undefined) => groupColor(id ? (groupOf(id) ?? { id }) : null);
