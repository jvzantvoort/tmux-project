#!/bin/bash
#
#  verify-binaries.sh <goos> <goarch> <directory> [gui]
#
#  Fails when a Go binary in <directory> is not built for <goos>/<goarch>.
#  With gui, tmux-project must have the desktop GUI and the other binaries
#  must not use cgo; without it, no binary may use cgo.
#

goos="$1"
goarch="$2"
directory="$3"
gui="$4"

if [[ -z "${goos}" || -z "${goarch}" || ! -d "${directory}" ]]; then
  echo "USAGE: $0 <goos> <goarch> <directory>" >&2
  exit 2
fi

build_setting() {
  local binary="$1"
  local name="$2"
  go version -m "${binary}" | awk -v key="${name}=" \
    '$1 == "build" && index($2, key) == 1 { print substr($2, length(key) + 1) }'
}

fail=0
found=0
for binary in "${directory}"/*; do
  [[ -f "${binary}" ]] || continue
  found=1
  bin_goos="$(build_setting "${binary}" GOOS)"
  bin_goarch="$(build_setting "${binary}" GOARCH)"
  echo "${binary}: ${bin_goos}/${bin_goarch}"
  if [[ "${bin_goos}" != "${goos}" || "${bin_goarch}" != "${goarch}" ]]; then
    echo "::error file=${binary}::built for ${bin_goos}/${bin_goarch}, expected ${goos}/${goarch}"
    fail=1
  fi

  bin_tags="$(build_setting "${binary}" -tags)"
  bin_cgo="$(build_setting "${binary}" CGO_ENABLED)"
  echo "${binary}: tags '${bin_tags}', CGO_ENABLED=${bin_cgo}"
  if [[ "${gui}" == "gui" && "$(basename "${binary}")" == "tmux-project" ]]; then
    if [[ ",${bin_tags}," != *",gui,"* || "${bin_cgo}" != "1" ]]; then
      echo "::error file=${binary}::built without the GUI"
      fail=1
    fi
  elif [[ "${bin_cgo}" != "0" ]]; then
    echo "::error file=${binary}::built with cgo, expected a static binary"
    fail=1
  fi
done

if [[ "${found}" == "0" ]]; then
  echo "::error::no binaries found in ${directory}"
  exit 1
fi
exit "${fail}"
