#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Kaio Cunha
# SPDX-License-Identifier: MIT-0
set -euo pipefail
tag=${1:?Pass a semantic version tag, such as v1.2.3}
fail() {
  echo 'Use a semantic version tag such as v1.2.3 or v1.2.3-rc.1.' >&2
  exit 1
}
[[ "$tag" == v* ]] || fail
version=${tag#v}
core=${version%%[-+]*}
[[ "$core" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail
suffix=${version#"$core"}
if [[ "$suffix" == -* ]]; then
  prerelease=${suffix#-}
  prerelease=${prerelease%%+*}
  [[ "$prerelease" =~ ^[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*$ ]] || fail
  IFS=. read -ra identifiers <<< "$prerelease"
  for identifier in "${identifiers[@]}"; do
    if [[ "$identifier" =~ ^[0-9]+$ ]] && [[ "$identifier" == 0?* ]]; then
      fail
    fi
  done
  suffix=${suffix#-"$prerelease"}
fi
if [[ "$suffix" == +* ]]; then
  metadata=${suffix#+}
  [[ "$metadata" =~ ^[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*$ ]] || fail
elif [[ -n "$suffix" ]]; then
  fail
fi
