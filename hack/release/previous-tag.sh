#!/usr/bin/env bash

# Copyright 2026 The Kubernetes Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Prints the tag that release notes for <tag> start from:
# - for a pre-release (v1.7.0-rc.0): the nearest earlier tag, release or pre-release;
# - for a release (v1.7.0): the previous release, skipping pre-releases, so the notes cover
#   everything since that release.

set -o errexit
set -o nounset
set -o pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $(basename "$0") <tag>" >&2
  exit 2
fi
tag="$1"

if [[ ! "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "'${tag}' is not a vMAJOR.MINOR.PATCH[-PRERELEASE] tag" >&2
  exit 2
fi

if [[ "${tag}" == *-* ]]; then
  git describe --tags --abbrev=0 --match 'v*' "${tag}^"
  exit 0
fi

previous="$( (git tag -l 'v*' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$'; echo "${tag}") | sort -u -V \
  | awk -v t="${tag}" '$0 == t { print prev; exit } { prev = $0 }')"
if [[ -z "${previous}" ]]; then
  echo "no release before ${tag}" >&2
  exit 1
fi
echo "${previous}"
