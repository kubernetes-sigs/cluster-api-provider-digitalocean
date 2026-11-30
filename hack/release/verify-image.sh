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

# Checks that the controller image for <version> has been promoted: the registry.k8s.io image
# exists and has the same digest as the staging image the release tag built.
#
# Usage: hack/release/verify-image.sh <version>

set -o errexit
set -o nounset
set -o pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $(basename "$0") <version>" >&2
  exit 2
fi
VERSION="$1"
STAGING_IMAGE="${STAGING_IMAGE:-gcr.io/k8s-staging-cluster-api-do/cluster-api-do-controller}:${VERSION}"
PROD_IMAGE="${PROD_IMAGE:-registry.k8s.io/cluster-api-do/cluster-api-do-controller}:${VERSION}"

digest() {
  docker buildx imagetools inspect "$1" --format '{{json .Manifest}}' | jq -r '.digest'
}

if ! staging="$(digest "${STAGING_IMAGE}")"; then
  echo "staging image ${STAGING_IMAGE} not found: did the image push job run for the tag?" >&2
  exit 1
fi
if ! prod="$(digest "${PROD_IMAGE}")"; then
  echo "production image ${PROD_IMAGE} not found: has it been promoted (kubernetes/k8s.io images.yaml)?" >&2
  exit 1
fi
echo "staging    ${STAGING_IMAGE} ${staging}"
echo "production ${PROD_IMAGE} ${prod}"
if [[ "${staging}" != "${prod}" ]]; then
  echo "the production image digest doesn't match the staging image" >&2
  exit 1
fi
echo "The production image matches the staging image."
