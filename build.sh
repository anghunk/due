#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
export GOTOOLCHAIN=go1.27.3
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.1.12297006"
export JAVA_HOME="${DUE_JDK:-/Applications/Android Studio.app/Contents/jbr/Contents/Home}"
export PATH="$JAVA_HOME/bin:$(go env GOPATH)/bin:$PATH"
mkdir -p dist
case "$1" in
android)
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 go mod download
 m=$(go list -m -f '{{.Dir}}' github.com/egoist/mygo)
 cp -R "$m" "$tmp/host"
 chmod -R u+w "$tmp/host"
 python3 android/host.py "$m" "$tmp"
 cp android/DueInstaller.kt android/DueIcons.kt "$tmp/host/internal/mobile/android/mygo/src/main/java/dev/mygo/"
 mkdir -p "$tmp/host/internal/mobile/android/app/src/main/res/xml"
 mkdir -p "$tmp/host/internal/mobile/android/app/src/main/res/drawable"
 cp android/due_gradient.xml "$tmp/host/internal/mobile/android/app/src/main/res/drawable/"
 cp android/extraction_rules.xml "$tmp/host/internal/mobile/android/app/src/main/res/xml/"
 cp "$tmp/android.go" "$tmp/host/cmd/mygo/android.go"
 (cd "$tmp/host";go build -o "$tmp/mygo" ./cmd/mygo)
 "$tmp/mygo" build -platform android
 ;;
web)
 go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 build -platform web
 cp web/bridge.js resources/NOTICE.txt dist/web/
 cd dist/web
 python3 - <<'PY'
import pathlib,hashlib,json
p=pathlib.Path('index.html')
p.write_text(p.read_text().replace("<title>Due</title>","<title>到期清单 · Due</title>").replace('lang="en"','lang="zh-CN"').replace('<script src="wasm_exec.js"', '<script src="bridge.js"></script><script src="wasm_exec.js"'))
files=sorted(str(x) for x in pathlib.Path('.').iterdir() if x.is_file() and x.name!='sw.js')
hashes={x:hashlib.sha256(pathlib.Path(x).read_bytes()).hexdigest() for x in files}
v=hashlib.sha256(pathlib.Path('../../web/sw.js').read_bytes()+b''.join(pathlib.Path(x).read_bytes() for x in files)).hexdigest()[:16]
pathlib.Path('sw.js').write_text("const version='due-"+v+"',assets="+json.dumps(files)+",hashes="+json.dumps(hashes)+";\n"+pathlib.Path('../../web/sw.js').read_text())
PY
 zip -q -FS ../Due-web.zip *
 ;;
*) echo 'usage: ./build.sh web|android'; exit 1;;
esac
