import { redirect } from '@sveltejs/kit';

// Categories moved to Troškovi → Kategorije; old links still work.
export function load() {
	redirect(308, '/categories');
}
