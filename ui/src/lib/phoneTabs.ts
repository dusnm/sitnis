// The pages a phone's bottom bar can hold (Podešavanja → Izgled), as the
// bar and the top bar's "more" menu show them.
import Bell from '@lucide/svelte/icons/bell';
import CalendarClock from '@lucide/svelte/icons/calendar-clock';
import ChartColumn from '@lucide/svelte/icons/chart-column';
import Folder from '@lucide/svelte/icons/folder';
import LayoutGrid from '@lucide/svelte/icons/layout-grid';
import Receipt from '@lucide/svelte/icons/receipt';
import Search from '@lucide/svelte/icons/search';
import Settings from '@lucide/svelte/icons/settings';
import Users from '@lucide/svelte/icons/users';
import type { PhoneTab } from './prefs';

export interface Place {
	href: string;
	/** Other pages it's selected on. */
	also?: string[];
	label: string;
	icon: typeof Bell;
}

export const PHONE_PLACES: Record<PhoneTab, Place> = {
	home: { href: '/home', label: 'Početna', icon: LayoutGrid },
	// Stavke (/items) and Kategorije (/categories) are its other views.
	expenses: { href: '/expenses', also: ['/items', '/categories'], label: 'Troškovi', icon: Receipt },
	search: { href: '/search', label: 'Pretraga', icon: Search },
	inbox: { href: '/inbox', label: 'Obaveštenja', icon: Bell },
	stats: { href: '/stats', label: 'Statistika', icon: ChartColumn },
	obligations: { href: '/obligations', label: 'Obaveze', icon: CalendarClock },
	household: { href: '/household', label: 'Domaćinstvo', icon: Users },
	files: { href: '/files', label: 'Datoteke', icon: Folder },
	settings: { href: '/settings', label: 'Podešavanja', icon: Settings }
};
