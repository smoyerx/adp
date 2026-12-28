#!/bin/sh
# Installs adp, the Agentic Development Protocol's command-line tool, from a
# GitHub release, after verifying it.
#
#   install.sh [<version> | latest] [--dir <path>]
#
# With no version, it installs the one the repository's committed ADP skills
# need. latest is the newest stable release, never a prerelease. adp goes in
# ~/.local/bin, or in the directory --dir gives.
#
# It needs gh, logged in or given a token in GH_TOKEN. It never prompts, and
# never edits a shell profile. It exits 0 when that adp is installed or was
# already in place. On any failure it exits 1, and leaves any adp already
# there as it was.

# The GitHub repository whose releases this installs: the script's only
# configuration. A fork changes this line to its own.
REPOSITORY=smoyerx/adp

set -eu

say() {
	printf '%s\n' "$*"
}

die() {
	printf 'adp install script: %s\n' "$*" >&2
	exit 1
}

# is_release_version succeeds when $1 is X.Y.Z or X.Y.Z-rc.N. The characters
# are checked first: grep matches line by line, so it alone would pass a
# value with a newline.
is_release_version() {
	case $1 in
	'' | *[!0-9rc.-]*) return 1 ;;
	esac
	printf '%s\n' "$1" |
		grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$'
}

# real_dir prints directory $1 with symbolic links resolved, or nothing.
real_dir() {
	(cd -P -- "$1" 2>/dev/null && pwd -P) || :
}

# version_of prints the version the adp at $1 gives, or nothing.
version_of() {
	"$1" --version 2>/dev/null </dev/null || :
}

# read_skills_version sets version to the one the committed skills need.
read_skills_version() {
	# In .adp/, the script belongs to the repository that holds it.
	root=$(cd -- "$(dirname -- "$0")" && pwd)
	case $root in
	*/.adp) root=${root%/.adp} ;;
	*) root=$(pwd) ;;
	esac

	version=
	for skill in "$root"/.agents/skills/adp-*/SKILL.md; do
		[ -e "$skill" ] || continue
		# adp-version, from the frontmatter only.
		found=$(awk '
			NR == 1 { if ($0 != "---") exit; next }
			$0 == "---" { exit }
			/^[ ]+adp-version:/ {
				sub(/^[ ]+adp-version:[ ]*/, "")
				if ($0 ~ /^".*"$/) $0 = substr($0, 2, length($0) - 2)
				print
			}' "$skill")
		# The value isn't printed: anyone who opens a pull request can choose it.
		is_release_version "$found" ||
			die "${skill#"$root"/} doesn't name a release version of adp. Restore the committed skills, or name the version to install, such as 0.2.0."
		case " $version " in
		*" $found "*) ;;
		*) version="${version:+$version }$found" ;;
		esac
	done

	case $version in
	'')
		die "$root has no ADP skills to read the version from. Name a version, such as 0.2.0, or latest, or run this from a repository that has ADP's skills."
		;;
	*' '*)
		die "the skills in $root/.agents/skills are at more than one version: $version. To restore them, run this script with the newest of these, then run adp install."
		;;
	esac
}

# check_tools checks the platform and the tools a download needs, and sets
# os, arch and sha256.
check_tools() {
	os=$(uname -s)
	arch=$(uname -m)
	platform="$os $arch"
	case $os in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) die "adp has no release for this platform, $platform: only Linux and macOS, on amd64 and arm64." ;;
	esac
	case $arch in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) die "adp has no release for this platform, $platform: only Linux and macOS, on amd64 and arm64." ;;
	esac
	# An x64 shell on an Apple Silicon Mac says x86_64.
	if [ "$os" = darwin ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || :)" = 1 ]; then
		arch=arm64
	fi

	command -v tar >/dev/null 2>&1 || die "tar isn't installed. Install it, then run this again."
	if command -v sha256sum >/dev/null 2>&1; then
		sha256=sha256sum
	elif command -v shasum >/dev/null 2>&1; then
		sha256='shasum -a 256'
	else
		die "neither sha256sum nor shasum is installed. Install one, then run this again."
	fi

	command -v gh >/dev/null 2>&1 ||
		die "gh, the GitHub CLI, isn't installed. Install it from https://cli.github.com, run gh auth login, then run this again."
	# An older gh answers --help for a command it doesn't have with the parent
	# command's help and exit status 0, so the help text is what tells.
	case $(gh release verify-asset --help 2>/dev/null || :) in
	*'gh release verify-asset '*) ;;
	*) die "this gh is too old to verify a release: it has no gh release verify-asset. Update gh to its latest version, then run this again." ;;
	esac
	gh auth token --hostname github.com >/dev/null 2>&1 ||
		die "gh isn't logged in to github.com. Run gh auth login, or set GH_TOKEN, then run this again."
}

# say_in_place reports that $1, already installed, is the version asked for.
say_in_place() {
	say "adp $version is already installed: $1"
	exit 0
}

# say_path prints the line that puts the install directory on PATH.
say_path() {
	if [ -n "$default" ]; then
		# The line is for a shell profile, which expands it.
		# shellcheck disable=SC2016
		say '  export PATH="$HOME/.local/bin:$PATH"'
	else
		say "  export PATH=\"$dir:\$PATH\""
	fi
}

main() {
	unset CDPATH
	export LC_ALL=C GH_PROMPT_DISABLED=1

	version=
	named=
	dir=
	while [ $# -gt 0 ]; do
		case $1 in
		--dir)
			[ -n "${2:-}" ] || die "--dir needs a path."
			dir=$2
			shift 2
			;;
		-*) die "unknown option. Usage: install.sh [<version> | latest] [--dir <path>]" ;;
		*)
			[ -z "$named" ] || die "more than one version given. Usage: install.sh [<version> | latest] [--dir <path>]"
			named=yes
			version=$1
			shift
			;;
		esac
	done

	# 1. Choose the version.
	checked=
	if [ -z "$named" ]; then
		read_skills_version
	elif [ "$version" = latest ]; then
		check_tools
		checked=yes
		tag=$(gh release view -R "$source" --json tagName --jq .tagName) ||
			die "found no latest stable release of $REPOSITORY. If it has only prereleases, name a version, such as 0.2.0-rc.1: https://github.com/$REPOSITORY/releases"
		version=${tag#v}
		is_release_version "$version" ||
			die "the latest release of $REPOSITORY isn't a release of adp. Name a version, such as 0.2.0."
	else
		is_release_version "$version" ||
			die "the version given isn't a release version. Name one such as 0.2.0 or 0.3.0-rc.1, with no leading v, or latest."
	fi

	# 2. Look for that version already in place.
	default=
	on_path=$(command -v adp || :)
	if [ -n "$dir" ]; then
		case $dir in
		/*) ;;
		*) dir=$(pwd)/$dir ;;
		esac
		[ "$(version_of "$dir/adp")" != "$version" ] || say_in_place "$dir/adp"
	else
		[ -n "${HOME:-}" ] || die "HOME isn't set. Give the directory to install in with --dir <path>."
		default=yes
		dir=$HOME/.local/bin
		if [ -n "$on_path" ]; then
			[ "$(version_of "$on_path")" != "$version" ] || say_in_place "$on_path"
			# 3. Stop at an adp that another tool put on PATH.
			on_path_dir=$(real_dir "$(dirname -- "$on_path")")
			[ "$on_path_dir" = "$(real_dir "$dir")" ] ||
				die "installed nothing. The adp on PATH is $on_path, outside ~/.local/bin. Update it to $version with the tool that put it there, then start a new shell or agent session."
		elif [ "$(version_of "$dir/adp")" = "$version" ]; then
			say "$dir isn't on PATH. Add this line to your shell's profile, then start a new session:"
			say_path
			say_in_place "$dir/adp"
		fi
	fi

	# 4. Check the platform and the tools.
	[ -n "$checked" ] || check_tools

	# 5. Download, into the install directory, so that the last step is a
	# rename within one file system.
	mkdir -p -- "$dir" || die "can't create $dir."
	tmp=
	trap '[ -z "$tmp" ] || rm -rf -- "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM
	tmp=$(mktemp -d "$dir/.adp-install.XXXXXX") || die "can't write to $dir."
	archive=adp_${version}_${os}_${arch}.tar.gz
	say "Downloading adp $version for $os/$arch from $REPOSITORY"
	gh release download "v$version" -R "$source" --pattern "$archive" --pattern checksums.txt --dir "$tmp" ||
		die "couldn't download adp $version. Check that it's a release: https://github.com/$REPOSITORY/releases"
	for file in "$archive" checksums.txt; do
		[ -f "$tmp/$file" ] || die "release v$version of $REPOSITORY has no $file."
	done

	# 6. Verify. Nothing is unpacked before both checks pass.
	want=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")
	got=$($sha256 <"$tmp/$archive")
	got=${got%% *}
	[ -n "$want" ] && [ "$want" = "$got" ] ||
		die "$archive doesn't match its checksum in the release's checksums.txt. Installed nothing."
	gh release verify-asset "v$version" "$tmp/$archive" -R "$source" >/dev/null ||
		die "couldn't verify GitHub's attestation for $archive. Installed nothing. ADP's first prereleases, 0.1.0-rc.1 to 0.1.0-rc.5, have none, so this script can't install them."

	# 7. Put it in place.
	tar -xzf "$tmp/$archive" -C "$tmp" adp || die "couldn't unpack $archive. Installed nothing."
	chmod 755 "$tmp/adp"
	[ "$(version_of "$tmp/adp")" = "$version" ] ||
		die "the adp in $archive doesn't run here as version $version. Installed nothing."
	mv -f -- "$tmp/adp" "$dir/adp" || die "couldn't replace $dir/adp."
	say "Installed adp $version: $dir/adp"

	# 8. Say what to do next.
	hash -r
	on_path=$(command -v adp || :)
	if [ -z "$on_path" ]; then
		say "$dir isn't on PATH. To run adp, add this line to your shell's profile, then start a new session:"
		say_path
	elif [ "$(real_dir "$(dirname -- "$on_path")")" != "$(real_dir "$dir")" ]; then
		say "Warning: another adp, $on_path, comes first on PATH. To run the one just installed, put its directory first:"
		say_path
	fi
}

# github.com is named so that a GH_HOST setting can't choose another host.
source=github.com/$REPOSITORY

# Everything runs from here, so a download cut short runs nothing.
main "$@"
