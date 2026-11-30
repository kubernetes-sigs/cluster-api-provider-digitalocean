# Externally managed cluster infrastructure

By default, CAPDO creates and deletes a cluster's infrastructure: the API server load balancer and,
if `spec.controlPlaneDNS` is set, its DNS record. If you manage that infrastructure some other
way, for example with Terraform or another controller, tell CAPDO to leave it alone with the
Cluster API [`cluster.x-k8s.io/managed-by`](https://cluster-api.sigs.k8s.io/developer/providers/contracts/infra-cluster#infracluster-support-for-externally-managed-infrastructure)
annotation on the `DOCluster`:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1beta1
kind: DOCluster
metadata:
  name: my-cluster
  annotations:
    cluster.x-k8s.io/managed-by: "my-infrastructure-manager"
spec:
  region: nyc1
```

The value of the annotation is not used. Its presence is enough.

## What CAPDO does

For a `DOCluster` with the annotation, CAPDO:

- creates nothing: no load balancer and no DNS record;
- deletes nothing, also when the `DOCluster` is deleted;
- doesn't change the `DOCluster` spec or status.

If the `DOCluster` already has CAPDO's finalizer, because the annotation was added after CAPDO
first reconciled it, CAPDO removes the finalizer when the `DOCluster` is deleted, so the deletion
can complete. It doesn't delete the load balancer or DNS record it may have created before.

`DOMachine`s of the cluster are still managed by CAPDO.

## What you need to provide

Whatever manages the infrastructure must:

- create a load balancer for the Kubernetes API server, in the `DOCluster`'s region and VPC, that
  forwards TCP on the API server port (default `6443`) to the control plane droplets. CAPDO tags
  control plane droplets with `sigs-k8s-io:capdo:<cluster name>:<Cluster UID>:apiserver`, so a load
  balancer that targets that tag picks them up as they are created;
- set `spec.controlPlaneEndpoint` (`host` and `port`) on the `DOCluster`;
- set `status.ready: true` on the `DOCluster` once the infrastructure is ready. Cluster API waits for
  it before creating machines.

`DOMachine`s are created in `spec.region` and, if set, in the VPC from `spec.network.vpc.vpc_uuid`,
so set those to match the infrastructure.
