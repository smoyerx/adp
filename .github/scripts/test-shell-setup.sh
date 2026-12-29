#!/bin/sh
# Tests an example in examples/setup/ whose tool sets up a shell:
#
#   .github/scripts/test-shell-setup.sh nix | devbox
#
# It makes a scratch repository from the example, this repository's committed
# skills and its root install.sh, then enters the example's shell with no adp
# installed, again with the right one in place, and with an older one. The
# adp it installs is the published release that the committed skills name.
#
# It needs the tool, git, and gh with a login or a token in GH_TOKEN.
set -eu

# A published release older than any the committed skills will name.
OLDER=0.1.0-rc.7

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

tool=${1:-}
case $tool in
nix | devbox) ;;
*) fail "name the example to test: nix or devbox" ;;
esac

source=$(cd -- "$(dirname -- "$0")/../.." && pwd)
want=$(sed -n 's/^ *adp-version: *"\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$source/.agents/skills/adp-list/SKILL.md")
[ -n "$want" ] || fail "the committed skills name no version"
[ "$want" != "$OLDER" ] || fail "the committed skills name $OLDER, so it isn't an older release"

work=$(mktemp -d)
work=$(cd -P -- "$work" && pwd)
trap 'rm -rf -- "$work"' EXIT
repo=$work/repo
adp=$repo/.tools/bin/adp

mkdir -p "$repo/.agents" "$repo/.adp" "$work/no-login" "$work/decoy"
cp -R "$source/examples/setup/$tool/." "$repo/"
cp -R "$source/.agents/skills" "$repo/.agents/skills"
cp "$source/install.sh" "$repo/.adp/install.sh"
chmod +x "$repo/.adp/install.sh"
echo '/.tools/' >"$repo/.gitignore"
git init -q "$repo"
# Nix reads only the files git knows.
git -C "$repo" add -A

# What runs in the shell: it records which adp the shell finds.
cat >"$work/probe" <<'EOF'
#!/bin/sh
{ command -v adp; adp --version; } >"$0.out"
EOF
printf '#!/bin/sh\necho decoy\n' >"$work/decoy/adp"
chmod +x "$work/probe" "$work/decoy/adp"

# enter runs the probe in the shell, given a description and any arguments
# for env, then checks that the shell finds the skills' adp in .tools/bin.
enter() {
	what=$1
	shift
	printf '\n== %s: %s\n' "$tool" "$what"
	rm -f "$work/probe.out"
	status=0
	(
		cd "$repo"
		case $tool in
		nix) env "$@" nix --extra-experimental-features 'nix-command flakes' develop -c "$work/probe" ;;
		devbox) env "$@" devbox run -- "$work/probe" ;;
		esac
	) >"$work/log" 2>&1 || status=$?
	cat "$work/log"
	[ "$status" = 0 ] || fail "$what: the shell exited $status"
	got=$(cat "$work/probe.out")
	[ "$got" = "$adp
$want" ] || fail "$what: want $adp at $want, but the shell found: $got"
}

downloaded() {
	grep -q '^Downloading adp ' "$work/log"
}

enter "no adp installed" "PATH=$PATH"
downloaded || fail "no adp installed: the hook downloaded nothing"

before=$(ls -i "$adp")
enter "the right adp in place" -u GH_TOKEN -u GITHUB_TOKEN "GH_CONFIG_DIR=$work/no-login"
! downloaded || fail "the right adp in place: the hook downloaded it again"
[ "$(ls -i "$adp")" = "$before" ] || fail "the right adp in place: the hook replaced it"

(cd "$repo" && .adp/install.sh "$OLDER" --dir .tools/bin)
[ "$("$adp" --version)" = "$OLDER" ] || fail "couldn't put $OLDER in place"
enter "an older adp in place" "PATH=$work/decoy:$PATH"

printf '\nPASS: %s\n' "$tool"
