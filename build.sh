#!/bin/bash

prog=$(realpath "$0") || exit 1
root=$(dirname "$prog")
rc=0

export CGO_ENABLED=0

function log_info { echo "[INFO] $*"; }
function log_error { echo "[ERRO] $*" >&2; }

function do_echo {
  echo "[CMD ] $*"
  local code
  TIMEFORMAT="[TIME] took %3lR"
  if time "$@"; then
    return 0
  else
    code=$?
    if [ "$rc" -eq 0 ]; then
      rc=$code
    fi
    log_error "return code $code"
    return "$code"
  fi
}

function usage {
  log_info "Usage: $(basename "$prog") [-h] [-g] [-b] [-t] [-v] [-i]"
  log_info "  -h, help:    Show this help message"
  log_info "  -g, gen:     Run go generate to fetch and verify embedded assets"
  log_info "  -b, build:   Build bin/gactus"
  log_info "  -t, test:    Run Go tests with per-package coverage"
  log_info "  -v, vet:     Run go vet"
  log_info "  -i, install: Install gactus with go install"
  log_info "Pass multiple actions as separate arguments, e.g. -g -t -v -b."
  log_info "Run gen before the first build, test, vet, or install. All actions use CGO_ENABLED=0."
  log_info "Set GACTUS_INTEGRATION=1 to include real WASM inference in tests."
}

cd "$root" || exit 1

if [ "$#" -eq 0 ]; then
  usage
fi

while [ "$#" -gt 0 ]; do
  arg=$1
  shift

  case "$arg" in
  -h | help)
    usage
    ;;
  -g | gen)
    do_echo go generate ./...
    ;;
  -b | build)
    do_echo mkdir -p bin/ &&
      do_echo go build -trimpath -ldflags "-s -w" -o bin/gactus .
    ;;
  -t | test)
    do_echo go test -cover ./...
    ;;
  -v | vet)
    do_echo go vet ./...
    ;;
  -i | install)
    do_echo go install -trimpath -ldflags "-s -w" .
    ;;
  *)
    log_error "Unknown argument $arg"
    usage
    exit 1
    ;;
  esac
done

exit "$rc"
