# Releasing Guide

## Prerequisites

- Make sure your local git has the following set of remote connections:

```shell
$ git remote -v
origin	    git@github.com:{YOUR_GITHUB_USERNAME}/cluster-api-provider-digitalocean.git (fetch)
origin	    git@github.com:{YOUR_GITHUB_USERNAME}/cluster-api-provider-digitalocean.git (push)
upstream	git@github.com:kubernetes-sigs/cluster-api-provider-digitalocean.git (fetch)
upstream	git@github.com:kubernetes-sigs/cluster-api-provider-digitalocean.git (push)
```

- Make sure your working tree (this project) is clean of untracked files:

```shell
$ git status
On branch master
nothing to commit, working tree clean
```

## Release Process

1. Create an env var `RELEASE_VERSION=v0.x.x` Ensure the version is prefixed with a `v`
2. If this is a new minor release create a new release branch and push it to github, for example:

```shell
git checkout -b release-0.4
git push upstream release-0.4
```

Otherwise, switch to it:

```shell
git checkout release-0.4
```

3. Tag the repository and push the tag:

```shell
git tag -a $RELEASE_VERSION -m $RELEASE_VERSION
git push upstream $RELEASE_VERSION
```

The cloudbuild will automatically trigger the build and push the images to the [staging registry][staging-registry]. Once the image is available, promote it to the [production registry][production registry]:

```shell
export GITHUB_TOKEN=<token that can push to your kubernetes/k8s.io fork>
make promote-images RELEASE_TAG=$RELEASE_VERSION
```

This uses [kpromo][image-promoter] to add the image digest to `registry.k8s.io/images/k8s-staging-cluster-api-do/images.yaml` on a branch of your `kubernetes/k8s.io` fork, and opens a pull request with the CAPDO maintainers as reviewers. It defaults to the owner of your `origin` remote as the fork; set `USER_FORK=<github-user>` to override it.

The image is only published once that pull request has been reviewed and merged in `kubernetes/k8s.io` and the promoter job has run. Check that `registry.k8s.io/cluster-api-do/cluster-api-do-controller:$RELEASE_VERSION` is available before publishing the release.

4. Create a draft release in github and associate it with the tag that was just created.
5. Run `make release RELEASE_TAG=$RELEASE_VERSION` to generate release manifests in the `./out` directory.
6. Attach files under the `./out` directory within the draft release.
7. Publish the release.

[staging-registry]: https://gcr.io/k8s-staging-cluster-api-do
[production registry]: https://registry.k8s.io
[image-promoter]: https://github.com/kubernetes-sigs/promo-tools
