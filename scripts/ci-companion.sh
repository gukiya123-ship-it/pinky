#!/bin/sh
# Builds this fork's companion APK on GitHub's runner: the Go build and the
# tests of what this fork changes, then Pinky's app for the phone
# (android/companion) signed with this fork's own release key, published as
# the release asset pinky-companion-enhanced.apk. Runs from
# .github/workflows/companion-apk.yml; the steps are here so that the
# workflow stays short.
#
# The key: DIYgod/pinky's release key lives only in its own secrets, so this
# fork carries one of its own. The first run makes it with keytool and
# commits it, base64, as .github/companion-release.p12.b64; every run after
# signs with the same key, so a new build installs over the old one as an
# update. Anyone who reads this repository can sign an APK the phone takes as
# an update of this app: it is this fork's key, and it is meant for the person
# this fork belongs to (docs/notes/unrestricted.md).
set -eu

repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
password=pinky-companion-fork
key=.github/companion-release.p12.b64
out=${RUNNER_TEMP:-/tmp}/out
mkdir -p "$out"

say() { echo "--- $*"; }

# --- Go: build, vet and test what this fork changes ------------------------
say "Go build and tests"
CGO_ENABLED=0 go build ./...
go vet ./internal/driver/... ./internal/gateway/... ./internal/mcp/...
# The packages this fork changes. internal/mcp's own suite starts MCP
# servers over HTTP and takes longer than a build step should wait for; it
# runs in the repository's CI workflow.
go test -count=1 -timeout 240s ./internal/driver/... ./internal/gateway/...

# --- The key ---------------------------------------------------------------
say "This fork's release key"
if [ ! -f "$key" ]; then
	echo "Making it (the first run only)"
	mkdir -p "$out/key"
	keytool -genkeypair -keystore "$out/key/companion.p12" -storetype PKCS12 \
		-alias pinky-companion -keyalg RSA -keysize 4096 -validity 10000 \
		-dname "CN=Pinky Companion (this fork), O=Pinky, C=KR" \
		-storepass "$password" >/dev/null 2>&1
	base64 -w0 "$out/key/companion.p12" >"$key"
	git config user.name "Pinky build"
	git config user.email "pinky@users.noreply.github.com"
	git add "$key"
	git commit -m "build(companion): this fork's release signing key"
	git push
fi
export PINKY_COMPANION_KEYSTORE="$repo/.github/companion-release.p12"
export PINKY_COMPANION_KEYSTORE_PASSWORD="$password"
base64 -d "$key" >"$PINKY_COMPANION_KEYSTORE"

# --- Gradle ----------------------------------------------------------------
say "Gradle"
cd "$repo/android/companion"
if ! ./gradlew --version >/dev/null 2>&1; then
	# services.gradle.org sends the wrapper on to GitHub's release
	# downloads, which stalled or answered 504 in some releases: fetch the
	# same file through GitHub's API into the folder the wrapper keeps it in.
	url=$(sed -n 's/^distributionUrl=//p' gradle/wrapper/gradle-wrapper.properties | sed 's/\\:/:/g')
	zip=${url##*/}
	name=${zip%.zip}
	version=${name#gradle-}
	version=${version%-bin}
	hash=$(python3 - "$url" <<'EOF'
import hashlib, sys
n = int.from_bytes(hashlib.md5(sys.argv[1].encode()).digest(), "big")
s = ""
while n:
    n, r = divmod(n, 36)
    s = "0123456789abcdefghijklmnopqrstuvwxyz"[r] + s
print(s)
EOF
	)
	dir=$HOME/.gradle/wrapper/dists/$name/$hash
	mkdir -p "$dir"
	try=1
	while [ "$try" -le 3 ]; do
		gh release download "v$version" --repo gradle/gradle-distributions --pattern "$zip" --dir "$dir" --clobber && break
		[ "$try" = 3 ] && exit 1
		try=$((try + 1))
		sleep 30
	done
fi

# --- The core, then the APK ------------------------------------------------
cd "$repo"
say "Pinky's core for the phone"
scripts/androidcore.sh core || echo "::warning::the core was not built; the APK has the stubs only"

say "The companion APK"
cd "$repo/android/companion"
./gradlew --quiet assembleRelease
apk=app/build/outputs/apk/release/app-release.apk
bt=$(ls -d "$ANDROID_HOME"/build-tools/* | sort -V | tail -1)
"$bt/apksigner" verify --print-certs "$apk" | grep -E 'DN|SHA-256' || true
cp "$apk" "$out/pinky-companion-enhanced.apk"
unzip -p "$apk" assets/pinky-companion.json || true
ls -l "$out/pinky-companion-enhanced.apk"

# --- Publish ---------------------------------------------------------------
say "The release"
tag="companion-${GITHUB_RUN_NUMBER:-$(date +%Y%m%d%H%M)}"
gh release create "$tag" "$out/pinky-companion-enhanced.apk#pinky-companion-enhanced.apk" \
	--repo "${GITHUB_REPOSITORY:-gukiya123-ship-it/pinky}" \
	--title "Pinky companion $tag" \
	--notes "Pinky's app for the phone, with this fork's native tools (docs/notes/native-tools.md), signed with this fork's own release key." ||
	gh release upload "$tag" "$out/pinky-companion-enhanced.apk#pinky-companion-enhanced.apk" --clobber --repo "${GITHUB_REPOSITORY:-gukiya123-ship-it/pinky}"

# The artifact the workflow uploads, so a run that cannot publish still
# leaves the APK.
if [ -n "${GITHUB_ENV:-}" ]; then
	echo "COMPANION_APK=$out/pinky-companion-enhanced.apk" >>"$GITHUB_ENV"
fi
say "Done: $out/pinky-companion-enhanced.apk"
