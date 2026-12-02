/** The full registration link for an invite path ("/register?invite=…"). */
export function inviteLink(path: string, origin: string): string {
	return new URL(path, origin).toString();
}
