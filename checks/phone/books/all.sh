#!/bin/bash
# Reruns the earlier browser tests, each on a fresh data folder.
cd ~/tezreader && go build -o /tmp/ui/dev ./cmd/devserver || exit 1
export PATH=/tmp/ui/bin:$PATH CODEX_HOME=$(mktemp -d /tmp/ui/run-XXXX)
one() { # script port book extra-args
  local T; T=$(mktemp -d /tmp/ui/run-XXXX)
  cd ~/tezreader; /tmp/ui/dev -addr 127.0.0.1:$2 -data "$T/data" -lib "$T/lib" -pick "$3" -save "$T/out.epub" $4 >"$T/log" 2>&1 &
  local D=$!
  sleep 2
  cd /tmp/ui; timeout 150 env NODE_OPTIONS=--require=/tmp/ui/shim.js node /tmp/ui/$1.js >/tmp/ui/$1.out 2>&1
  kill $D
  echo "== $1: $(grep -c '^ok' /tmp/ui/$1.out) ok"
  grep -v '^ok' /tmp/ui/$1.out | cut -c1-240
}
one t 8765 /tmp/ui/novel.epub
one z 8771 /tmp/ui/many.zip
one l 8772 /tmp/ui/many.zip
one c2 8773 /tmp/ui/novel.epub
one e 8774 /tmp/ui/novel.epub
