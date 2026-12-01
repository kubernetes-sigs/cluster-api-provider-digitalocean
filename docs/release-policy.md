# Release Support and Backports

This page says which CAPDO releases get fixes, what we backport to them, and who looks after releases and CI.

## Supported releases

Each CAPDO minor release is built on one Cluster API minor release (see the
[compatibility table](../README.md#compatibility-with-cluster-api-and-kubernetes-versions)), and each has a
`release-X.Y` branch.

| Release              | Branch           | What it gets                                     | Until                                    |
|----------------------|------------------|--------------------------------------------------|------------------------------------------|
| Latest minor (N)     | `release-1.N`    | Bug fixes, security fixes and docs               | The next minor release                   |
| Previous minor (N-1) | `release-1.(N-1)`| Security fixes and fixes that block an upgrade   | Four months after the next minor release |
| Older                | none             | Nothing                                          |                                          |

New features go to `main` only and ship in the next minor release.

A CAPDO release can only be supported while its Cluster API release can run on a supported Kubernetes version. If
Cluster API stops supporting the version a CAPDO release is built on, we may end that release's support early and
say so in the release notes.

When v1.7.0 is released:

- v1.7 becomes the supported release.
- v1.6 gets only fixes that keep the upgrade to v1.7 working, such as v1.6.1. It's built on Cluster API v1.6, which
  is no longer supported upstream, and its e2e tests are optional.
- v1.5 and older get nothing, and their Prow jobs are removed.

## What we backport

To the latest release branch:

- Bug fixes and security fixes.
- Dependency updates that fix a security issue or a bug that affects users.
- Documentation and CI fixes for that branch.

To the previous release branch, only security fixes and fixes that block an upgrade.

We don't backport new features, API changes or Cluster API minor version updates.

## How to backport

1. Merge the fix to `main` first.
2. On the merged pull request, comment `/cherry-pick release-1.N`. The cherry-pick bot opens a pull request against
   the branch. You can also comment before the pull request merges, and the bot opens it after the merge.
3. If the cherry-pick doesn't apply cleanly, open the pull request yourself. Title it `[release-1.N] <original
   title>` and link the original pull request.

A backport needs the same review and approval as any other pull request, and its own release note.

## Owners

- **Releases:** the `cluster-api-do-maintainers` in [OWNERS_ALIASES](../OWNERS_ALIASES). Each minor release has a
  tracking issue that names its release lead. [docs/releasing.md](releasing.md) covers the release steps.
- **CI:** the Prow jobs are in kubernetes/test-infra, under
  [`config/jobs/kubernetes-sigs/cluster-api-provider-digitalocean`][prow-jobs]. The approvers in that directory's
  `OWNERS` file review job changes. The DigitalOcean account the e2e tests run in is managed by the CAPDO maintainers.

## Branch lifecycle

When a new `release-1.N` branch is created (see [docs/releasing.md](releasing.md#release-branch-new-minor-releases)):

- Add presubmit and periodic jobs for `release-1.N` in kubernetes/test-infra.
- Remove the jobs for `release-1.(N-2)`, which is no longer supported.
- When `release-1.(N-1)` drops to security fixes only, its e2e jobs can be made optional if they stop working.

The image-push job already runs for every `release-1.*` branch and every tag, so it needs no change.

[prow-jobs]: https://github.com/kubernetes/test-infra/tree/master/config/jobs/kubernetes-sigs/cluster-api-provider-digitalocean
