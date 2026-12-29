#!/bin/bash
# Builds Tezroid.apk on Linux. Needs: go, a JDK, dalvik-exchange, aapt2, zipalign, apksigner,
# and an Android 14 platform jar (KIT/android.jar).
# Usage: KIT=/path/to/kit KEY=/path/to/tezroid-key.p12 PASS=/path/to/password.txt ./build.sh out.apk
set -euo pipefail
OUT=$(realpath -m "${1:-Tezroid.apk}")
cd "$(dirname "$(readlink -f "$0")")"
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
VERSION=$(cat VERSION); CODE=$(awk -F. '{print $1*10000+$2*100+$3}' VERSION)
JAR=${KIT:?}/android.jar

# The PDF part (wazero) can compile on Android, but its list of systems does not name it.
cp -r "$(go list -m -f '{{.Dir}}' github.com/tetratelabs/wazero)" "$W/wazero" && chmod -R u+w "$W/wazero"
sed -i 's/case "linux", "darwin"/case "linux", "android", "darwin"/' "$W/wazero/internal/platform/platform.go"
grep -q '"android"' "$W/wazero/internal/platform/platform.go"
cp go.mod go.sum "$W/" && go mod edit -replace "github.com/tetratelabs/wazero=$W/wazero" "$W/go.mod"
mkdir -p "$W/apk/lib/arm64-v8a" "$W/gen" "$W/classes"
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -modfile "$W/go.mod" -trimpath -ldflags "-s -w" -o "$W/apk/lib/arm64-v8a/libtezroid.so" .

aapt2 compile --dir android/res -o "$W/res.zip"
aapt2 link -I "$JAR" --manifest android/AndroidManifest.xml --java "$W/gen" -o "$W/apk.zip" \
  --min-sdk-version 26 --target-sdk-version 35 --version-name "$VERSION" --version-code "$CODE" "$W/res.zip"
javac -nowarn -Xlint:-options -encoding UTF-8 --release 8 -cp "$JAR" -d "$W/classes" $(find android/java "$W/gen" -name '*.java')
dalvik-exchange --dex --min-sdk-version=26 --output="$W/apk/classes.dex" "$W/classes"
(cd "$W/apk" && zip -q -X -9 -r "$W/apk.zip" classes.dex lib)
zipalign -f -p 4 "$W/apk.zip" "$W/aligned.apk"
apksigner sign --ks "${KEY:?}" --ks-type PKCS12 --ks-key-alias tezroid --ks-pass "file:${PASS:?}" \
  --v1-signing-enabled false --v2-signing-enabled true --v3-signing-enabled true --out "$OUT" "$W/aligned.apk"
rm -f "$OUT.idsig"
apksigner verify --min-sdk-version 26 "$OUT"
ls -l "$OUT"
