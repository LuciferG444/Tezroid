#!/bin/bash
# one.sh test port book: runs one browser test on a fresh folder
cd ~/tezreader && go build -o /tmp/ui/dev ./cmd/devserver || exit 1
export PATH=/tmp/ui/bin:$PATH
T=$(mktemp -d /tmp/ui/run-XXXX); mkdir "$T/data" "$T/moved"; ln -s /tmp/tts/d1 "$T/data/voice"
L=lib; [ $1 = f ] && L=f7
/tmp/ui/dev -addr 127.0.0.1:$2 -data "$T/data" -lib "$T/$L" -dir "$T/moved" -pick $3 -save "$T/o.epub" >"$T/log" 2>&1 & D=$!
sleep 2; cd /tmp/ui; timeout 200 $( [ $1 = v ] || echo env NODE_OPTIONS=--require=/tmp/ui/shim.js ) node $1.js >$1.out 2>&1; kill $D
echo "== $1 $(grep -c ^ok $1.out) ok"; grep -v ^ok $1.out | cut -c1-600
