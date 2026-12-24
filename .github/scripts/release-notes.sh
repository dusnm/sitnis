#!/bin/sh
# Release checks and notes for .github/workflows/release.yml (and task
# release:prepare).
#
#   release-notes.sh check vX.Y.Z   the tag matches the changelog's newest
#                                   release and SITNIS_VERSION in
#                                   docker/prod/.env.example; prints
#                                   version=X.Y.Z
#   release-notes.sh notes vX.Y.Z   the release's notes, in Markdown
#
# The notes are docs/releases/X.Y.Z.md when there is one (written by hand,
# in English), or else the changelog's highlights; then an "Upgrading"
# section made here.
set -eu

cmd=${1:?check or notes}
tag=${2:?give the tag, vX.Y.Z}
v=${tag#v}
printf '%s' "$v" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "$tag isn't a release tag (vX.Y.Z)" >&2; exit 1; }

changelog=ui/src/lib/changelog.ts

# The changelog's newest release: the first version: '…' after "releases".
newest=$(sed -n "/^export const releases/,\$ s/^[[:space:]]*version: '\([^']*\)'.*/\1/p" "$changelog" | head -n 1)
pinned=$(sed -n 's/^SITNIS_VERSION=//p' docker/prod/.env.example)

case $cmd in
check)
	fail=0
	[ "$newest" = "$v" ] || { echo "$changelog's newest release is $newest, not $v: add $v at the top" >&2; fail=1; }
	[ "$pinned" = "$v" ] || { echo "docker/prod/.env.example has SITNIS_VERSION=$pinned, not $v (task release:prepare sets it)" >&2; fail=1; }
	[ $fail = 0 ] || exit 1
	echo "version=$v"
	;;
notes)
	if [ -f "docs/releases/$v.md" ]; then
		cat "docs/releases/$v.md"
	else
		# The release's entry: from its version line to the next entry.
		# shellcheck disable=SC1003 # awk unescapes the changelog's \'
		awk -v v="$v" '
			$0 ~ "version: '\''" v "'\''" { on = 1; next }
			on && /^\t\{/ { exit }
			on && /^\t\t\t'\''/ {
				line = $0
				sub(/^\t\t\t'\''/, "", line); sub(/'\'',?$/, "", line)
				gsub(/\\'\''/, "'\''", line)
				print "- " line
			}
			on && /action:/ {
				line = $0
				sub(/.*action: '\''/, "", line); sub(/'\'',?$/, "", line)
				print ""; print "**Šta treba uraditi:** " line
			}
		' "$changelog"
	fi

	echo
	echo "## Upgrading"
	echo
	if [ -f "docs/upgrade/$v.sql" ]; then
		echo "This release changes the database (\`docs/upgrade/$v.sql\`). \`sitnisctl upgrade\` backs it up and applies the change for you; the server won't start until it's applied."
	else
		echo "No database changes."
	fi
	cat <<-EOF

		\`\`\`sh
		sudo /usr/local/docker/sitnis/prod/sitnisctl upgrade $v
		\`\`\`

		It downloads this release's files, backs up the database, runs \`sitnis migrate\` (every release's database changes you don't have yet, in order), restarts and checks the server, and rolls back if it doesn't come up. A server without \`sitnisctl\` yet: see "Upgrading" in [docs/deployment.md](https://github.com/dusnm/sitnis/blob/v$v/docs/deployment.md#upgrading).

		Image: \`dusnm1/sitnis:$v\` (linux/amd64, linux/arm64).
	EOF
	;;
*)
	echo "unknown command $cmd" >&2
	exit 2
	;;
esac
