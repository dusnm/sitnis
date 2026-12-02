// The signed-in user's own profile (GET /profile), shared by the header
// and the settings page.

import { get } from './api';
import { session } from './session.svelte';
import type { Profile } from './types';

export const profile = $state({ data: null as Profile | null });

export async function loadProfile(): Promise<Profile> {
	const { data } = await get<Profile>('/profile');
	setProfile(data);

	return data;
}

export function setProfile(p: Profile | null) {
	profile.data = p;
	if (p) session.name = p.display_name;
}
