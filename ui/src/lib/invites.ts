/** The full registration link for an invite path ("/register?invite=…"). */
export function inviteLink(path: string, origin: string): string {
	return new URL(path, origin).toString();
}

/**
 * The invite code in what was typed or pasted: the code itself, or a
 * whole registration link ("https://…/register?invite=…"), whose code is
 * taken out. Spaces around it are dropped; codes are case-sensitive.
 */
export function inviteCode(input: string): string {
	const text = input.trim();
	if (/^https?:\/\//i.test(text) || text.startsWith('/register')) {
		try {
			const code = new URL(text, 'https://sitnis.invalid').searchParams.get('invite');
			if (code) return code.trim();
		} catch {
			// Not a link after all: use it as typed.
		}
	}

	return text;
}
