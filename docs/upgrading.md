# Upgrading from v1.6 to v1.7

CAPDO v1.6 is built on Cluster API v1.6, and CAPDO v1.7 on Cluster API v1.14. Cluster API supports upgrading at
most three minor versions at a time, and there are no CAPDO releases for the Cluster API versions in between. A
management cluster running CAPDO v1.6 therefore moves the Cluster API core providers first, in three steps, with
CAPDO v1.6 still installed, and upgrades CAPDO to v1.7 last:

| Step | Cluster API (core, kubeadm bootstrap and control plane) | CAPDO  | clusterctl | Management cluster Kubernetes |
|------|---------------------------------------------------------|--------|------------|-------------------------------|
| 0    | v1.6 (start)                                            | v1.6.1 | v1.6.x     | v1.25 to v1.29                |
| 1    | v1.9                                                    | v1.6.1 | v1.9.x     | v1.28 to v1.32                |
| 2    | v1.12                                                   | v1.6.1 | v1.12.x    | v1.31 to v1.35                |
| 3    | v1.14                                                   | v1.6.1 | v1.14.x    | v1.33 to v1.37                |
| 4    | v1.14                                                   | v1.7.0 | v1.14.x    | v1.33 to v1.37                |

The management cluster Kubernetes column is the range Cluster API supports for that step. No single Kubernetes
version is supported for the whole path, so the management cluster itself has to be upgraded along the way, for
example to v1.32 before step 2 and to v1.33 or later before step 3.

## Before you start

- **Back up the management cluster.** `clusterctl move --to-directory <dir>` writes all Cluster API objects to
  files.
- **Upgrade CAPDO to v1.6.1 first.** CAPDO v1.6.0 runs a `gcr.io/kubebuilder/kube-rbac-proxy:v0.4.1` sidecar, and
  that image is no longer available. A running pod keeps working, but a rescheduled one stays in
  `ImagePullBackOff`, the deployment never becomes available, and the `clusterctl upgrade` steps wait for it.
  [v1.6.1](https://github.com/kubernetes-sigs/cluster-api-provider-digitalocean/releases/tag/v1.6.1) only changes
  the sidecar to `registry.k8s.io/kubebuilder/kube-rbac-proxy:v0.16.0`. Upgrade with clusterctl v1.6:

  ```shell
  clusterctl upgrade apply --infrastructure capdo-system/digitalocean:v1.6.1
  ```

  If you can't upgrade, point the sidecar at the new image instead:

  ```shell
  kubectl -n capdo-system set image deployment/capdo-controller-manager \
    kube-rbac-proxy=registry.k8s.io/kubebuilder/kube-rbac-proxy:v0.16.0
  kubectl -n capdo-system rollout status deployment/capdo-controller-manager
  ```

  CAPDO v1.7 no longer has the sidecar.
- **Check the workload clusters' Kubernetes versions.** Each Cluster API version supports a range of workload
  cluster versions: v1.24 to v1.29 for Cluster API v1.6, v1.27 to v1.32 for v1.9, v1.29 to v1.35 for v1.12, and
  v1.31 to v1.37 for v1.14. Before each step, upgrade workload clusters that are older than the next step
  supports. Each Kubernetes upgrade needs a DigitalOcean image for the new version (see [images.md](images.md)).
- Use the clusterctl version of the step's target Cluster API version. A newer clusterctl refuses to upgrade to a
  core provider that implements the older `v1beta1` contract, as Cluster API v1.9 does.

Workload clusters keep running throughout. CAPDO v1.6 keeps reconciling them with each Cluster API version in
the table until step 4.

## Steps

Steps 1 to 3 upgrade the Cluster API providers and leave CAPDO alone. Run each one with the clusterctl binary for
that version, after any management or workload cluster upgrades it needs:

```shell
# Step 1, with clusterctl v1.9.x
clusterctl upgrade apply --core cluster-api:v1.9.11 \
  --bootstrap kubeadm:v1.9.11 --control-plane kubeadm:v1.9.11 --wait-providers

# Step 2, with clusterctl v1.12.x
clusterctl upgrade apply --core cluster-api:v1.12.11 \
  --bootstrap kubeadm:v1.12.11 --control-plane kubeadm:v1.12.11 --wait-providers

# Step 3, with clusterctl v1.14.x
clusterctl upgrade apply --core cluster-api:v1.14.4 \
  --bootstrap kubeadm:v1.14.4 --control-plane kubeadm:v1.14.4 --wait-providers
```

Use the latest patch release of each minor version; the versions above were the latest when this guide was
written. clusterctl also upgrades cert-manager when the new version needs it.

Step 4 upgrades CAPDO:

```shell
# Step 4, with clusterctl v1.14.x
clusterctl upgrade apply --infrastructure capdo-system/digitalocean:v1.7.0 --wait-providers
clusterctl upgrade plan
```

`clusterctl upgrade plan` should then report every provider as up to date for the `v1beta2` contract.

## What changes with CAPDO v1.7

- `DOMachine` and `DOMachineTemplate` have a new `publicNetworking` field. It defaults to `true`, which is the
  v1.6 behaviour, so existing templates show `publicNetworking: true` after the upgrade and no machines are
  replaced.
- The controller uses the standard Cluster API manager flags. Metrics are served over HTTPS on `:8443`
  (`--diagnostics-address`) by the manager itself, instead of by the kube-rbac-proxy sidecar. The deprecated
  `--metrics-bind-address` and `--metrics-secure` flags still work when they are set explicitly.
- See the [v1.7.0 release notes](https://github.com/kubernetes-sigs/cluster-api-provider-digitalocean/releases)
  for everything else.

## How this path was tested

The path above was tested with a kind management cluster on Kubernetes v1.32.11 and a workload `Cluster` from the
v1.6.0 cluster template, using Cluster API v1.6.8, v1.9.11, v1.12.11 and v1.14.4. CAPDO v1.6.0 ran with the
kube-rbac-proxy workaround. After every step, all providers were available, the CAPDO controller had not
restarted, and the workload cluster's Cluster API and CAPDO objects were unchanged. During step 2, Cluster API
moved its storage version to `v1beta2`. The test used placeholder DigitalOcean credentials, so it covers the
management cluster and not the provisioning of new machines.
