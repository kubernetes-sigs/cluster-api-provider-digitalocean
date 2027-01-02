# Copyright 2020 The Kubernetes Authors.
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

# If you update this file, please follow
# https://suva.sh/posts/well-documented-makefiles

# Ensure Make is run with bash shell as some syntax below is bash-specific
SHELL:=/usr/bin/env bash

.DEFAULT_GOAL:=help

GOPATH  := $(shell go env GOPATH)
GOARCH  := $(shell go env GOARCH)
GOOS    := $(shell go env GOOS)
GOPROXY := $(shell go env GOPROXY)
ifeq ($(GOPROXY),)
GOPROXY := https://proxy.golang.org
endif
export GOPROXY

# Active module mode, as we use go modules to manage dependencies
export GO111MODULE=on

# Directories.
ROOT_DIR:=$(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))
TOOLS_DIR := hack/tools
TOOLS_BIN_DIR := $(abspath $(TOOLS_DIR)/bin)
BIN_DIR := $(abspath $(ROOT_DIR)/bin)
TEST_E2E_DIR := test/e2e
REPO_ROOT := $(shell git rev-parse --show-toplevel)
ARTIFACTS ?= $(REPO_ROOT)/_artifacts
E2E_DATA_DIR ?= $(ROOT_DIR)/$(TEST_E2E_DIR)/data
KUBETEST_CONF_PATH ?= $(abspath $(E2E_DATA_DIR)/kubetest/conformance.yaml)
GO_INSTALL = ./scripts/go_install.sh

# curl retries
CURL_RETRIES=3

# Files
E2E_CONF_FILE ?= $(REPO_ROOT)/test/e2e/config/digitalocean-dev.yaml
E2E_CONF_FILE_ENVSUBST := $(ROOT_DIR)/test/e2e/config/digitalocean-dev-envsubst.yaml

# Define Docker related variables. Releases should modify and double check these vars.
export GCP_PROJECT ?= $(shell gcloud config get-value project)
REGISTRY ?= gcr.io/$(GCP_PROJECT)
STAGING_REGISTRY := gcr.io/k8s-staging-cluster-api-do
PROD_REGISTRY := registry.k8s.io/cluster-api-do
IMAGE_NAME ?= cluster-api-do-controller
CONTROLLER_IMG ?= $(REGISTRY)/$(IMAGE_NAME)
TAG ?= dev
ARCH ?= amd64
ALL_ARCH = amd64 arm arm64 ppc64le s390x

# Allow overriding manifest generation destination directory
MANIFEST_ROOT ?= config
CRD_ROOT ?= $(MANIFEST_ROOT)/crd/bases
WEBHOOK_ROOT ?= $(MANIFEST_ROOT)/webhook
RBAC_ROOT ?= $(MANIFEST_ROOT)/rbac

# Allow overriding the e2e configurations
GINKGO_FOCUS ?= Workload cluster creation
GINKGO_SKIP ?= API Version Upgrade
GINKGO_NODES ?= 3
GINKGO_NOCOLOR ?= false
GINKGO_ARGS ?=
GINKGO_TIMEOUT ?= 2h
GINKGO_POLL_PROGRESS_AFTER ?= 10m
GINKGO_POLL_PROGRESS_INTERVAL ?= 1m

# Allow overriding the imagePullPolicy
PULL_POLICY ?= Always

# The Dockerfile uses BuildKit features (--platform, BUILDPLATFORM, TARGETARCH).
DOCKER_BUILDKIT ?= 1
export DOCKER_BUILDKIT
# Push plain per-arch images. With the containerd image store, BuildKit otherwise adds a provenance
# attestation, which turns each per-arch image into an index that `docker manifest create` rejects.
BUILDX_NO_DEFAULT_ATTESTATIONS ?= 1
export BUILDX_NO_DEFAULT_ATTESTATIONS

# Hosts running SELinux need :z added to volume mounts
SELINUX_ENABLED := $(shell cat /sys/fs/selinux/enforce 2> /dev/null || echo 0)

ifeq ($(SELINUX_ENABLED),1)
  DOCKER_VOL_OPTS?=:z
endif

KIND_CLUSTER_NAME ?= capdo

# set --output-base used for conversion-gen which needs to be different for in GOPATH and outside GOPATH dev
ifneq ($(abspath $(ROOT_DIR)),$(GOPATH)/src/sigs.k8s.io/cluster-api-provider-digitalocean)
  OUTPUT_BASE := --output-base=$(ROOT_DIR)
endif

# CI
CAPDO_WORKER_CLUSTER_KUBECONFIG ?= "/tmp/kubeconfig"

# Build time versioning details.
LDFLAGS := $(shell hack/version.sh)

# Other tools versions
CERT_MANAGER_VER := v1.14.4

## --------------------------------------
##@ Help
## --------------------------------------

help:  ## Display this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-25s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

## --------------------------------------
##@ Binaries
## --------------------------------------

# Binaries.
CONTROLLER_GEN_VER := v0.23.0
CONTROLLER_GEN_BIN := controller-gen
CONTROLLER_GEN := $(TOOLS_BIN_DIR)/$(CONTROLLER_GEN_BIN)-$(CONTROLLER_GEN_VER)

CONVERSION_GEN_VER := v0.37.0
CONVERSION_GEN_BIN := conversion-gen
CONVERSION_GEN := $(TOOLS_BIN_DIR)/$(CONVERSION_GEN_BIN)-$(CONVERSION_GEN_VER)

ENVSUBST_VER := v1.4.3
ENVSUBST_BIN := envsubst
ENVSUBST := $(TOOLS_BIN_DIR)/$(ENVSUBST_BIN)

GOLANGCI_LINT_VER := v2.16.0
GOLANGCI_LINT_BIN := golangci-lint
GOLANGCI_LINT := $(TOOLS_BIN_DIR)/$(GOLANGCI_LINT_BIN)-$(GOLANGCI_LINT_VER)

KUSTOMIZE_VER := v4.5.7
KUSTOMIZE_BIN := kustomize
KUSTOMIZE := $(TOOLS_BIN_DIR)/$(KUSTOMIZE_BIN)-$(KUSTOMIZE_VER)

MOCKGEN_VER := v0.6.0
MOCKGEN_BIN := mockgen
MOCKGEN := $(TOOLS_BIN_DIR)/$(MOCKGEN_BIN)-$(MOCKGEN_VER)

SETUP_ENVTEST_VER := v0.25.0
SETUP_ENVTEST_BIN := setup-envtest
SETUP_ENVTEST := $(abspath $(TOOLS_BIN_DIR)/$(SETUP_ENVTEST_BIN)-$(SETUP_ENVTEST_VER))
export KUBEBUILDER_ENVTEST_KUBERNETES_VERSION ?= 1.37.0


GINKGO_VER := v2.41.1
GINKGO_BIN := ginkgo
GINKGO := $(TOOLS_BIN_DIR)/$(GINKGO_BIN)-$(GINKGO_VER)
GINKGO_PKG := github.com/onsi/ginkgo/v2/ginkgo

KUBECTL_VER := v1.31.3
KUBECTL_BIN := $(TOOLS_BIN_DIR)/kubectl
KUBECTL := $(KUBECTL_BIN)-$(KUBECTL_VER)

KPROMO_VER := v4.8.1
KPROMO_BIN := kpromo
KPROMO := $(abspath $(TOOLS_BIN_DIR)/$(KPROMO_BIN)-$(KPROMO_VER))
# KPROMO_PKG may have to change if KPROMO_VER changes its major version.
KPROMO_PKG := sigs.k8s.io/promo-tools/v4/cmd/kpromo

TIMEOUT := $(shell command -v timeout || command -v gtimeout)

## --------------------------------------
##@ Testing
## --------------------------------------

$(ARTIFACTS):
	mkdir -p $@

.PHONY: test
test: generate $(SETUP_ENVTEST) ## Run tests
	KUBEBUILDER_ASSETS="$$($(SETUP_ENVTEST) use --use-env -p path $(KUBEBUILDER_ENVTEST_KUBERNETES_VERSION))" go test -v -covermode=atomic -coverprofile=coverage.tmp.out ./api/... ./cloud/... ./cmd/... ./internal/... ./util/...
	@cat coverage.tmp.out | grep -v "generated" > coverage.out
	@rm coverage.tmp.out

.PHONY: test-e2e ## Run e2e tests using clusterctl
test-e2e: e2e-image $(ENVSUBST) $(GINKGO) $(KIND) $(KUSTOMIZE)  ## Run e2e tests
	$(ENVSUBST) < $(E2E_CONF_FILE) > $(E2E_CONF_FILE_ENVSUBST) && \
	time $(GINKGO) -v --trace -poll-progress-after=$(GINKGO_POLL_PROGRESS_AFTER) -poll-progress-interval=$(GINKGO_POLL_PROGRESS_INTERVAL) \
	--tags=e2e --focus="$(GINKGO_FOCUS)" -skip="$(GINKGO_SKIP)" --nodes=$(GINKGO_NODES) --no-color=$(GINKGO_NOCOLOR) \
	--timeout=$(GINKGO_TIMEOUT) --output-dir="$(ARTIFACTS)" --junit-report="junit.e2e_suite.1.xml" $(GINKGO_ARGS) ./test/e2e -- \
			-e2e.config="$(E2E_CONF_FILE_ENVSUBST)" \
			-e2e.artifacts-folder="$(ARTIFACTS)" $(E2E_ARGS)

.PHONY: test-conformance
test-conformance: e2e-image $(ENVSUBST) $(GINKGO) $(KIND) $(KUSTOMIZE) ## Run conformance test on workload cluster
	$(ENVSUBST) < $(E2E_CONF_FILE) > $(E2E_CONF_FILE_ENVSUBST) && \
	time $(GINKGO) -v --trace -poll-progress-after=$(GINKGO_POLL_PROGRESS_AFTER) -poll-progress-interval=$(GINKGO_POLL_PROGRESS_INTERVAL) \
	--tags=e2e --focus="$(GINKGO_FOCUS)" -skip="$(GINKGO_SKIP)" --nodes=$(GINKGO_NODES) --no-color=$(GINKGO_NOCOLOR) \
	--timeout=$(GINKGO_TIMEOUT) --output-dir="$(ARTIFACTS)" --junit-report="junit.conformance_suite.1.xml" $(GINKGO_ARGS) ./test/e2e -- \
			-e2e.config="$(E2E_CONF_FILE_ENVSUBST)" \
			-kubetest.config-file=$(KUBETEST_CONF_PATH) \
			-e2e.artifacts-folder="$(ARTIFACTS)" $(E2E_ARGS)

.PHONY: e2e-image
e2e-image:
	docker build --build-arg ldflags="$(LDFLAGS)" --tag="gcr.io/k8s-staging-cluster-api-do/cluster-api-do-controller:e2e" .


.PHONY: binaries
binaries: manager ## Builds and installs all binaries

.PHONY: manager
manager: ## Build manager binary.
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/manager ./cmd

## --------------------------------------
## Tooling Binaries
## --------------------------------------

$(CONTROLLER_GEN): ## Build controller-gen from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) sigs.k8s.io/controller-tools/cmd/controller-gen $(CONTROLLER_GEN_BIN) $(CONTROLLER_GEN_VER)

$(CONVERSION_GEN): ## Build conversion-gen.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) k8s.io/code-generator/cmd/conversion-gen $(CONVERSION_GEN_BIN) $(CONVERSION_GEN_VER)

$(ENVSUBST): ## Build envsubst from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) github.com/a8m/envsubst/cmd/envsubst $(ENVSUBST_BIN) $(ENVSUBST_VER)

$(GOLANGCI_LINT): ## Build golangci-lint from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) github.com/golangci/golangci-lint/v2/cmd/golangci-lint $(GOLANGCI_LINT_BIN) $(GOLANGCI_LINT_VER)

$(KUSTOMIZE): ## Build kustomize from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) sigs.k8s.io/kustomize/kustomize/v4 $(KUSTOMIZE_BIN) $(KUSTOMIZE_VER)

$(MOCKGEN): ## Build mockgen from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) go.uber.org/mock/mockgen $(MOCKGEN_BIN) $(MOCKGEN_VER)

$(SETUP_ENVTEST): ## Build setup-envtest from tools folder.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) sigs.k8s.io/controller-runtime/tools/setup-envtest $(SETUP_ENVTEST_BIN) $(SETUP_ENVTEST_VER)

$(GINKGO): ## Build ginkgo.
	GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) $(GINKGO_PKG) $(GINKGO_BIN) $(GINKGO_VER)

$(KPROMO): ## Build kpromo.
	GOTOOLCHAIN=auto GOBIN=$(TOOLS_BIN_DIR) $(GO_INSTALL) $(KPROMO_PKG) $(KPROMO_BIN) $(KPROMO_VER)

$(KUBECTL): ## Build kubectl
	mkdir -p $(TOOLS_BIN_DIR)
	rm -f "$(KUBECTL)*"
	curl --retry $(CURL_RETRIES) -fsL https://dl.k8s.io/release/$(KUBECTL_VER)/bin/$(GOOS)/$(GOARCH)/kubectl -o $(KUBECTL)
	ln -sf "$(KUBECTL)" "$(KUBECTL_BIN)"
	chmod +x "$(KUBECTL_BIN)" "$(KUBECTL)"

.PHONY: $(KUBECTL_BIN)
$(KUBECTL_BIN): $(KUBECTL) ## Building kubectl from the tools folder

## --------------------------------------
##@ Linting
## --------------------------------------

.PHONY: lint
lint: $(GOLANGCI_LINT) ## Lint codebase
	$(GOLANGCI_LINT) run -v

lint-full: $(GOLANGCI_LINT) ## Run slower linters to detect possible issues
	$(GOLANGCI_LINT) run -v --fast=false

## --------------------------------------
##@ Generate
## --------------------------------------

.PHONY: modules
modules: ## Runs go mod to ensure proper vendoring.
	go mod tidy

.PHONY: generate
generate: ## Generate code
	$(MAKE) generate-go
	$(MAKE) generate-manifests

.PHONY: generate-go
generate-go: $(CONTROLLER_GEN) $(CONVERSION_GEN) $(MOCKGEN) ## Runs Go related generate targets
	$(CONTROLLER_GEN) \
		paths=./cmd \
		paths=./... \
		paths=./$(EXP_DIR)/api/... \
		object:headerFile=./hack/boilerplate/boilerplate.generatego.txt
	$(MAKE) generate-go-conversions
	go generate ./...

.PHONY: generate-go-conversions
generate-go-conversions: $(CONVERSION_GEN) ## Generate conversion code for older API versions
	# Remove the previous output first; otherwise conversion-gen treats its functions as manual conversions.
	rm -f ./api/v1alpha4/zz_generated.conversion.go ./api/v1beta1/zz_generated.conversion.go
	$(CONVERSION_GEN) \
		--output-file=zz_generated.conversion.go \
		--go-header-file=./hack/boilerplate/boilerplate.generatego.txt \
		./api/v1alpha4 ./api/v1beta1

.PHONY: generate-manifests
generate-manifests: $(CONTROLLER_GEN) ## Generate manifests e.g. CRD, RBAC etc.
	$(CONTROLLER_GEN) \
		paths=./cmd \
		paths=./api/... \
		crd:crdVersions=v1 \
		rbac:roleName=manager-role \
		output:crd:dir=$(CRD_ROOT) \
		output:webhook:dir=$(WEBHOOK_ROOT) \
		webhook
	$(CONTROLLER_GEN) \
		paths=./cmd \
		paths=./internal/controller/... \
		output:rbac:dir=$(RBAC_ROOT) \
		rbac:roleName=manager-role

## --------------------------------------
## Docker
## --------------------------------------

.PHONY: docker-build
docker-build: ## Build the docker image for controller-manager for ARCH
	docker build --platform linux/$(ARCH) --build-arg goproxy=$(GOPROXY) --build-arg ldflags="$(LDFLAGS)" . -t $(CONTROLLER_IMG)-$(ARCH):$(TAG)
	$(MAKE) set-manifest-image MANIFEST_IMG=$(CONTROLLER_IMG)-$(ARCH) MANIFEST_TAG=$(TAG) TARGET_RESOURCE="./config/default/manager_image_patch.yaml"
	$(MAKE) set-manifest-pull-policy TARGET_RESOURCE="./config/default/manager_pull_policy.yaml"

.PHONY: docker-push
docker-push: ## Push the docker image
	docker push $(CONTROLLER_IMG)-$(ARCH):$(TAG)

## --------------------------------------
## Docker — All ARCH
## --------------------------------------

.PHONY: docker-build-all ## Build all the architecture docker images
docker-build-all: $(addprefix docker-build-,$(ALL_ARCH))

docker-build-%:
	$(MAKE) ARCH=$* docker-build

.PHONY: docker-push-all ## Push all the architecture docker images
docker-push-all: $(addprefix docker-push-,$(ALL_ARCH))
	$(MAKE) docker-push-manifest

docker-push-%:
	$(MAKE) ARCH=$* docker-push

.PHONY: docker-push-manifest
docker-push-manifest: ## Push the fat manifest docker image.
	## Minimum docker version 18.06.0 is required for creating and pushing manifest images.
	## The platform of each entry comes from the image config, which docker-build sets with --platform.
	docker manifest create --amend $(CONTROLLER_IMG):$(TAG) $(shell echo $(ALL_ARCH) | sed -e "s~[^ ]*~$(CONTROLLER_IMG)\-&:$(TAG)~g")
	docker manifest push --purge ${CONTROLLER_IMG}:${TAG}
	MANIFEST_IMG=$(CONTROLLER_IMG) MANIFEST_TAG=$(TAG) $(MAKE) set-manifest-image
	$(MAKE) set-manifest-pull-policy

.PHONY: set-manifest-image
set-manifest-image:
	$(info Updating kustomize image patch file for default resource)
	sed -i'' -e 's@image: .*@image: '"${MANIFEST_IMG}:$(MANIFEST_TAG)"'@' ./config/default/manager_image_patch.yaml

.PHONY: set-manifest-pull-policy
set-manifest-pull-policy:
	$(info Updating kustomize pull policy file for default resource)
	sed -i'' -e 's@imagePullPolicy: .*@imagePullPolicy: '"$(PULL_POLICY)"'@' ./config/default/manager_pull_policy.yaml

## --------------------------------------
##@ Release
## --------------------------------------

# The release tag is the tag on HEAD. Set RELEASE_TAG to generate artifacts for another version,
# for example to try release-manifests on an untagged commit.
RELEASE_TAG ?= $(shell git describe --tags --exact-match 2>/dev/null)
RELEASE_DIR := out
# Throwaway kustomize overlay that sets the production image, so no tracked file is edited.
RELEASE_KUSTOMIZE_DIR := $(RELEASE_DIR)/.kustomize

$(RELEASE_DIR):
	mkdir -p $(RELEASE_DIR)/

.PHONY: release
release: clean-release ## Generate the release artifacts in out/ from the checked-out RELEASE_TAG. Builds no images and edits no tracked files.
	@if [ -z "$(RELEASE_TAG)" ]; then echo "RELEASE_TAG is not set and HEAD has no tag: check out the release tag first"; exit 1; fi
	@if [ "$$(git rev-parse HEAD)" != "$$(git rev-parse --verify --quiet '$(RELEASE_TAG)^{commit}')" ]; then echo "HEAD is not at $(RELEASE_TAG): check out the release tag first"; exit 1; fi
	@if [ -n "$$(git status --porcelain)" ]; then echo "The working tree has uncommitted changes: release from a clean checkout of $(RELEASE_TAG)"; exit 1; fi
	$(MAKE) verify-release-metadata
	$(MAKE) release-manifests
	$(MAKE) release-templates

.PHONY: verify-release-metadata
verify-release-metadata: ## Verify metadata.yaml has a release series for RELEASE_TAG
	@if [ -z "$(RELEASE_TAG)" ]; then echo "RELEASE_TAG must be set"; exit 1; fi
	@major=$$(echo "$(RELEASE_TAG)" | sed -n 's/^v\([0-9]*\)\.\([0-9]*\)\..*/\1/p'); \
	minor=$$(echo "$(RELEASE_TAG)" | sed -n 's/^v\([0-9]*\)\.\([0-9]*\)\..*/\2/p'); \
	if [ -z "$$major" ] || [ -z "$$minor" ]; then echo "RELEASE_TAG $(RELEASE_TAG) is not a vMAJOR.MINOR.PATCH version"; exit 1; fi; \
	if ! grep -A1 -E "^- major: $$major$$" metadata.yaml | grep -q -E "^  minor: $$minor$$"; then \
		echo "metadata.yaml has no release series $$major.$$minor for $(RELEASE_TAG)"; exit 1; \
	fi

.PHONY: release-manifests
release-manifests: $(KUSTOMIZE) $(RELEASE_DIR) ## Build metadata.yaml and infrastructure-components.yaml for RELEASE_TAG, using the production image
	@if [ -z "$(RELEASE_TAG)" ]; then echo "RELEASE_TAG must be set"; exit 1; fi
	cp metadata.yaml $(RELEASE_DIR)/metadata.yaml
	rm -rf $(RELEASE_KUSTOMIZE_DIR) && mkdir -p $(RELEASE_KUSTOMIZE_DIR)
	cd $(RELEASE_KUSTOMIZE_DIR) && \
		$(KUSTOMIZE) create --resources ../../config/default && \
		$(KUSTOMIZE) edit set image $(STAGING_REGISTRY)/$(IMAGE_NAME)=$(PROD_REGISTRY)/$(IMAGE_NAME):$(RELEASE_TAG) && \
		$(KUSTOMIZE) edit add patch --kind Deployment --name controller-manager \
			--patch '[{"op":"replace","path":"/spec/template/spec/containers/0/imagePullPolicy","value":"IfNotPresent"}]'
	$(KUSTOMIZE) build $(RELEASE_KUSTOMIZE_DIR) > $(RELEASE_DIR)/infrastructure-components.yaml
	rm -rf $(RELEASE_KUSTOMIZE_DIR)
	@if ! grep -q -F "image: $(PROD_REGISTRY)/$(IMAGE_NAME):$(RELEASE_TAG)" $(RELEASE_DIR)/infrastructure-components.yaml; then \
		echo "infrastructure-components.yaml doesn't use $(PROD_REGISTRY)/$(IMAGE_NAME):$(RELEASE_TAG)"; exit 1; \
	fi

.PHONY: release-templates
release-templates: $(RELEASE_DIR) ## Copy the cluster templates to publish with a release
	cp templates/cluster-template* $(RELEASE_DIR)/

.PHONY: release-staging
release-staging: ## Builds and push container images to the staging bucket.
	REGISTRY=$(STAGING_REGISTRY) $(MAKE) docker-build-all docker-push-all release-alias-tag

RELEASE_ALIAS_TAG=$(PULL_BASE_REF)

.PHONY: release-alias-tag
release-alias-tag: # Adds the tag to the last build tag.
	gcloud container images add-tag $(CONTROLLER_IMG):$(TAG) $(CONTROLLER_IMG):$(RELEASE_ALIAS_TAG)

# The repository release notes are generated for. GitHub Actions sets GITHUB_REPOSITORY, so a
# release workflow run on a fork generates them for the fork.
GITHUB_REPOSITORY ?= kubernetes-sigs/cluster-api-provider-digitalocean

.PHONY: release-notes
release-notes: $(RELEASE_DIR) ## Generate release notes with GitHub's generator. Requires gh, PREVIOUS_VERSION and RELEASE_TAG.
	@if [ -z "$(RELEASE_TAG)" ] || [ -z "$(PREVIOUS_VERSION)" ]; then echo "RELEASE_TAG and PREVIOUS_VERSION must be set"; exit 1; fi
	gh api repos/$(GITHUB_REPOSITORY)/releases/generate-notes \
		-f tag_name=$(RELEASE_TAG) \
		-f previous_tag_name=$(PREVIOUS_VERSION) \
		--jq .body > $(RELEASE_DIR)/RELEASE_NOTES.md
	@echo "Release notes written to $(RELEASE_DIR)/RELEASE_NOTES.md"

# The GitHub user whose kubernetes/k8s.io fork kpromo pushes the promotion branch to. Defaults to
# the owner of the origin remote (git@github.com:<user>/... or https://github.com/<user>/...).
USER_FORK ?= $(shell git config --get remote.origin.url | sed -E 's,^(git@github\.com:|https://github\.com/),,; s,/.*,,')
IMAGE_REVIEWERS ?= $(shell hack/release/get-project-maintainers.sh)

.PHONY: promote-images
promote-images: $(KPROMO) ## Open the kubernetes/k8s.io PR that promotes the RELEASE_TAG image to registry.k8s.io. Requires GITHUB_TOKEN.
	@if [ -z "$(RELEASE_TAG)" ]; then echo "RELEASE_TAG must be set"; exit 1; fi
	@if [ -z "$(USER_FORK)" ]; then echo "USER_FORK must be set to your GitHub user (the owner of your kubernetes/k8s.io fork)"; exit 1; fi
	$(KPROMO) pr --project cluster-api-do --tag $(RELEASE_TAG) --reviewers "$(IMAGE_REVIEWERS)" --fork $(USER_FORK) --image $(IMAGE_NAME)

## --------------------------------------
##@ Development
## --------------------------------------

.PHONY: create-cluster
create-cluster: $(CLUSTERCTL) ## Create a development Kubernetes cluster on DigitalOcean using examples
	$(CLUSTERCTL) \
	create cluster -v 4 \
	--bootstrap-flags="name=clusterapi" \
	--bootstrap-type kind \
	-m ./examples/_out/controlplane.yaml \
	-c ./examples/_out/cluster.yaml \
	-p ./examples/_out/provider-components.yaml \
	-a ./examples/addons.yaml

# This is used in the get-kubeconfig call below in the create-cluster-management target. It may be overridden by the
# e2e-conformance.sh script, which is why we need it as a variable here.
CLUSTER_NAME ?= test1

.PHONY: create-management-cluster
create-management-cluster: $(KUSTOMIZE) $(ENVSUBST)
	## Create kind management cluster.
	$(MAKE) kind-create

	# Install cert manager and wait for availability
	./hack/install-cert-manager.sh $(CERT_MANAGER_VER)

	# Deploy CAPI
	curl --retry $(CURL_RETRIES) -sSL https://github.com/kubernetes-sigs/cluster-api/releases/download/v1.5.2/cluster-api-components.yaml | $(ENVSUBST) | kubectl apply -f -

	# Deploy CAPDO
	kind load docker-image $(CONTROLLER_IMG)-$(ARCH):$(TAG) --name=capdo
	$(KUSTOMIZE) build config/default | $(ENVSUBST) | kubectl apply -f -

	# Wait for CAPI pods
	kubectl wait --for=condition=Available --timeout=5m -n capi-system deployment -l cluster.x-k8s.io/provider=cluster-api
	kubectl wait --for=condition=Available --timeout=5m -n capi-kubeadm-bootstrap-system deployment -l cluster.x-k8s.io/provider=bootstrap-kubeadm
	kubectl wait --for=condition=Available --timeout=5m -n capi-kubeadm-control-plane-system deployment -l cluster.x-k8s.io/provider=control-plane-kubeadm

	# Wait for CAPDO pods
	kubectl wait --for=condition=Ready --timeout=5m -n capdo-system pod -l cluster.x-k8s.io/provider=infrastructure-digitalocean

	# required sleep for when creating management and workload cluster simultaneously
	sleep 10
	@echo 'Set kubectl context to the kind management cluster by running "kubectl config set-context kind-clusterapi"'

.PHONY: create-workload-cluster
create-workload-cluster: $(KUSTOMIZE) $(ENVSUBST)
	# Create workload Cluster.
	$(KUSTOMIZE) build templates | $(ENVSUBST) | kubectl apply -f -

	# Wait for the kubeconfig to become available.
	${TIMEOUT} 5m bash -c "while ! kubectl get secrets | grep $(CLUSTER_NAME)-kubeconfig; do sleep 1; done"
	# Get kubeconfig and store it locally.
	kubectl get secrets $(CLUSTER_NAME)-kubeconfig -o json | jq -r .data.value | base64 --decode > $(CAPDO_WORKER_CLUSTER_KUBECONFIG)
	${TIMEOUT} 15m bash -c "while ! kubectl --kubeconfig=$(CAPDO_WORKER_CLUSTER_KUBECONFIG) get nodes | grep master; do sleep 1; done"

	# Deploy calico
	kubectl --kubeconfig=$(CAPDO_WORKER_CLUSTER_KUBECONFIG) apply -f https://docs.projectcalico.org/manifests/calico.yaml

	@echo 'run "kubectl --kubeconfig=$(CAPDO_WORKER_CLUSTER_KUBECONFIG) ..." to work with the new target cluster'

.PHONY: delete-workload-cluster
delete-workload-cluster: $(CLUSTERCTL) ## Deletes the development Kubernetes Cluster "$CLUSTER_NAME"
	@echo 'Your DO resources will now be deleted, this can take some minutes'
	$(CLUSTERCTL) \
	delete cluster -v 4 \
	--bootstrap-type kind \
	--bootstrap-flags="name=clusterapi" \
	--cluster $(CLUSTER_NAME) \
	--kubeconfig ./kubeconfig \
	-p ./examples/_out/provider-components.yaml \

## --------------------------------------
## Tilt / Kind
## --------------------------------------

.PHONY: kind-create
kind-create: $(KUBECTL) ## create capg kind cluster if needed
	./scripts/kind-with-registry.sh

.PHONY: kind-delete
kind-delete: ## Destroys the "capdo" kind cluster.
	kind delete cluster --name=$(KIND_CLUSTER_NAME)

.PHONY: tilt-up
tilt-up: $(ENVSUBST) $(KUSTOMIZE) $(KUBECTL) kind-create ## start tilt and build kind cluster if needed
	EXP_CLUSTER_RESOURCE_SET=true tilt up

.PHONY: delete-cluster
delete-cluster: delete-workload-cluster  ## Deletes the example kind cluster "capdo"
	kind delete cluster --name=$(KIND_CLUSTER_NAME)

## --------------------------------------
##@ Verification
## --------------------------------------

.PHONY: verify ## Verify all
verify: verify-boilerplate verify-modules verify-gen verify-go-version

.PHONY: verify-boilerplate
verify-boilerplate: ## Verify boilerplate
	./hack/verify-boilerplate.sh

# Go version: the `go` directive in go.mod is the Go version we build and release with.
# The Dockerfile builder image must use the same version; bump both together.
.PHONY: verify-go-version
verify-go-version: ## Verify the Dockerfile builder image uses the go.mod Go version
	@mod_go=$$(go mod edit -json | sed -n 's/.*"Go": "\(.*\)".*/\1/p'); \
	dockerfile_go=$$(sed -n 's/^FROM .*golang:\([^@ ]*\).*/\1/p' Dockerfile | head -n1); \
	if [ -z "$$mod_go" ] || [ "$$mod_go" != "$$dockerfile_go" ]; then \
		echo "Go version mismatch: go.mod has go $$mod_go, Dockerfile builder is golang:$$dockerfile_go"; exit 1; \
	fi

.PHONY: verify-modules
verify-modules: modules ## Verify go module files
	@if !(git diff --quiet HEAD -- go.sum go.mod); then \
		echo "go module files are out of date"; exit 1; \
	fi

verify-gen: generate ## Verify generated files
	@if !(git diff --quiet HEAD); then \
		echo "generated files are out of date, run make generate"; exit 1; \
	fi

## --------------------------------------
##@ Misc
## --------------------------------------

.PHONY: vet
vet: ## Runs the Go vet command on this project
	go vet ./...

## --------------------------------------
##@ Cleanup
## --------------------------------------

.PHONY: clean
clean: ## Remove all generated files
	$(MAKE) clean-bin
	$(MAKE) clean-temporary

.PHONY: clean-bin
clean-bin: ## Remove all generated binaries
	rm -rf bin
	rm -rf hack/tools/bin

.PHONY: clean-temporary
clean-temporary: ## Remove all temporary files and folders
	rm -f minikube.kubeconfig
	rm -f kubeconfig

.PHONY: clean-release
clean-release: ## Remove the release folder
	rm -rf $(RELEASE_DIR)

.PHONY: clean-examples
clean-examples: ## Remove all the temporary files generated in the examples folder
	rm -rf examples/_out/
	rm -f examples/core-components/*-components.yaml
	rm -f examples/provider-components/provider-components-*.yaml

.PHONY: do-janitor
do-janitor: ## Cleanup old resources in the DO account
	go run hack/do-janitor/do-janitor.go
