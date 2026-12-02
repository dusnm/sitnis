// The home page's greeting, by the time of day on this device.

export interface Greeting {
	text: string;
	emoji: string;
}

/**
 * "Dobro jutro" from 5 to 11:59 (with coffee), "Dobar dan" from 12 to
 * 17:59 (sun), "Dobro veče" from 18 until 5 in the morning (moon).
 */
export function greeting(now: Date = new Date()): Greeting {
	const h = now.getHours();
	if (h >= 5 && h < 12) return { text: 'Dobro jutro', emoji: '☕' };
	if (h >= 12 && h < 18) return { text: 'Dobar dan', emoji: '☀️' };
	return { text: 'Dobro veče', emoji: '🌙' };
}
