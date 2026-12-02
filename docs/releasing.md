# Releasing Guide

This guide is for CAPDO maintainers. It covers minor releases (`vX.Y.0`), patch releases
(`vX.Y.Z`) and pre-releases (`vX.Y.0-alpha.N`, `-beta.N`, `-rc.N`).
Which releases get patch releases, and what to backport, is in [release-policy.md](release-policy.md).

A release goes through these stages:

1. Prepare the branch: `metadata.yaml`, and for a new minor release the release branch and its Prow jobs.
2. Push the tag. Cloud Build pushes the controller image to the staging registry, and the
   [Release workflow][release-workflow] creates a draft GitHub release with the manifests.
3. Promote the image to `registry.k8s.io`.
4. Run the [Verify release workflow][verify-release-workflow], review the notes and publish the draft.
5. Announce the release.

## Prerequisites

- You are in the `cluster-api-do-maintainers` alias in [`OWNERS_ALIASES`](../OWNERS_ALIASES), so you can push tags
  and publish releases.
- You have a fork of [kubernetes/k8s.io](https://github.com/kubernetes/k8s.io), for the image promotion pull request.
- Your remotes look like this:

  ```shell
  $ git remote -v
  origin    git@github.com:<your-github-user>/cluster-api-provider-digitalocean.git (fetch)
  origin    git@github.com:<your-github-user>/cluster-api-provider-digitalocean.git (push)
  upstream  git@github.com:kubernetes-sigs/cluster-api-provider-digitalocean.git (fetch)
  upstream  git@github.com:kubernetes-sigs/cluster-api-provider-digitalocean.git (push)
  ```

- `gh` is installed and logged in.

Set the version you are releasing:

```shell
export RELEASE_VERSION=v1.7.0
```

## 1. Prepare the branch

### metadata.yaml

[`metadata.yaml`](../metadata.yaml) maps each CAPDO minor release to the Cluster API contract it implements, and
clusterctl reads it to choose a version. Every `vX.Y` series needs an entry before its first tag, pre-releases
included. `make release` fails if the entry is missing:

```yaml
- major: 1
  minor: 7
  contract: v1beta1
```

Add the entry with a pull request to `main`, and cherry-pick it to the release branch if that already exists.
When the release supports a new Cluster API contract, also add it to the compatibility table in the
[README](../README.md).

### Release branch (new minor releases)

Patch releases are tagged on an existing `release-X.Y` branch. For a new minor release, create the branch from
`main` before tagging the `.0` release or its first release candidate:

```shell
git fetch upstream
git push upstream upstream/main:refs/heads/release-1.7
```

Then add presubmit jobs for the branch in kubernetes/test-infra, under
[`config/jobs/kubernetes-sigs/cluster-api-provider-digitalocean`][prow-jobs]. Copy the previous branch's file
(for example `cluster-api-provider-digitalocean-presubmits-release-1-6.yaml` to `...-release-1-7.yaml`), then
replace the branch, job names and testgrid tab names. Pull requests to the new branch can't merge until those
jobs exist.
In the same pull request, remove the jobs for the branch that is no longer supported (see
[release-policy.md](release-policy.md#branch-lifecycle)).

Alpha and beta releases are usually tagged on `main`.

## 2. Tag the release

Tag the commit on the release branch, or on `main` for an alpha or beta, and push the tag to `upstream`:

```shell
git fetch upstream
git checkout upstream/release-1.7   # or upstream/main for an alpha or beta
git tag -s -a "${RELEASE_VERSION}" -m "${RELEASE_VERSION}"
git push upstream "${RELEASE_VERSION}"
```

The tag starts two things:

- The `post-cluster-api-provider-digitalocean-push-images` Prow job runs [`cloudbuild.yaml`](../cloudbuild.yaml).
  It builds the multi-arch controller image and pushes
  `gcr.io/k8s-staging-cluster-api-do/cluster-api-do-controller:${RELEASE_VERSION}`.
- The [Release workflow][release-workflow] runs `make release`, which generates `metadata.yaml`,
  `infrastructure-components.yaml` (using the `registry.k8s.io` image) and the cluster templates. It writes their
  `checksums.txt`, generates the release notes, and creates a **draft** GitHub release with all of them attached.
  Tags with `-alpha`, `-beta` or `-rc` are marked as pre-releases.

The artifacts are reproducible: `make release` with the tag checked out writes the same files to `out/`.

## 3. Promote the image

The release manifests point at `registry.k8s.io/cluster-api-do/cluster-api-do-controller:${RELEASE_VERSION}`,
so the image has to be promoted before the release is published. Once the staging image exists, run:

```shell
export GITHUB_TOKEN=<token that can push to your kubernetes/k8s.io fork>
make promote-images RELEASE_TAG="${RELEASE_VERSION}"
```

This uses [kpromo][kpromo] to add the staging image digest to
`registry.k8s.io/images/k8s-staging-cluster-api-do/images.yaml` on a branch of your `kubernetes/k8s.io` fork,
and opens a pull request with the CAPDO maintainers as reviewers. The fork defaults to the owner of your `origin`
remote; set `USER_FORK=<github-user>` to use another one.

The image is published only after that pull request is reviewed and merged in kubernetes/k8s.io and the promoter
job has run.

## 4. Verify and publish

When the image is on `registry.k8s.io`, run the [Verify release workflow][verify-release-workflow]:

```shell
gh workflow run verify-release.yaml --repo kubernetes-sigs/cluster-api-provider-digitalocean \
  -f tag="${RELEASE_VERSION}"
```

The workflow does three things:

- It checks that the `registry.k8s.io` image has the same digest as the staging image.
- It regenerates the release artifacts from the tag. Compare the checksums it prints with `checksums.txt` in the
  draft.
- It smoke-tests them. It installs Cluster API and CAPDO with clusterctl into a kind cluster, waits for the
  controller, and has the API server dry-run every cluster template.

To run the same checks locally, use `hack/release/verify-image.sh` and `hack/release/smoke-test.sh`.

Then edit the draft release:

- GitHub generates the release notes from the pull requests merged since the previous release:
  - for a `.0` or patch release, that is the previous release, skipping pre-releases;
  - for a pre-release, it is the previous tag.

  Add a short summary at the top. Cover the highlights, the supported Cluster API and Kubernetes versions, and
  any breaking changes or upgrade steps.
- Publish the release. Leave "Set as the latest release" checked only for the highest stable release.

## 5. Announce

Announce stable releases, and release candidates that need testing, in the `#cluster-api` channel on
[Kubernetes Slack](https://slack.k8s.io/), with a link to the release notes.

## Bumping Cluster API

Each CAPDO minor release usually moves to a newer Cluster API minor version. When bumping it:

- [ ] Update the `sigs.k8s.io/cluster-api` modules in `go.mod` (`cluster-api`, `cluster-api/api` and
      `cluster-api/test`), plus the matching `controller-runtime` and `k8s.io/*` versions. Run `go mod tidy`.
- [ ] Read the Cluster API [provider migration notes][capi-migrations] for each minor version you move past, and
      apply the changes they list.
- [ ] Update the tool versions in the [`Makefile`](../Makefile) that follow Cluster API, for example
      `controller-gen`, `conversion-gen`, `setup-envtest` and `KUBEBUILDER_ENVTEST_KUBERNETES_VERSION`.
- [ ] Run `make generate` and commit the generated code and CRDs.
- [ ] Update the Cluster API version and providers in the e2e configs
      ([`digitalocean-ci.yaml`](../test/e2e/config/digitalocean-ci.yaml),
      [`digitalocean-dev.yaml`](../test/e2e/config/digitalocean-dev.yaml)), and add the new Cluster API minor to
      [`test/e2e/data/metadata/cluster-api/metadata.yaml`](../test/e2e/data/metadata/cluster-api/metadata.yaml).
- [ ] Update the Kubernetes versions used by the e2e tests, and build DigitalOcean images for them if needed
      (see [images.md](images.md)).
- [ ] Update the Cluster API version in the [`Tiltfile`](../Tiltfile).
- [ ] Add the new CAPDO minor to [`metadata.yaml`](../metadata.yaml) if it isn't there yet.
- [ ] Update the clusterctl upgrade test in [`digitalocean-ci.yaml`](../test/e2e/config/digitalocean-ci.yaml):
      `CAPI_VERSION_CLUSTERCTL_UPGRADE_TO`, `CAPDO_VERSION_CLUSTERCTL_UPGRADE_TO`, and the older provider versions
      and steps in [`clusterctl_upgrade_test.go`](../test/e2e/clusterctl_upgrade_test.go) if the supported upgrade
      path changes.
- [ ] Run `make lint test` and the e2e tests, including the upgrade tests.

[release-workflow]: ../.github/workflows/release.yaml
[verify-release-workflow]: ../.github/workflows/verify-release.yaml
[prow-jobs]: https://github.com/kubernetes/test-infra/tree/master/config/jobs/kubernetes-sigs/cluster-api-provider-digitalocean
[kpromo]: https://github.com/kubernetes-sigs/promo-tools
[capi-migrations]: https://cluster-api.sigs.k8s.io/developer/providers/migrations/overview
