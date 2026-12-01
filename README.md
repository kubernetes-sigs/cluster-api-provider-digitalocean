# Kubernetes Cluster API Provider DigitalOcean

<p align="center"><img alt="capi" src="https://github.com/kubernetes-sigs/cluster-api/raw/master/docs/book/src/images/introduction.png" width="160x" /><img alt="capi" src="https://upload.wikimedia.org/wikipedia/commons/f/ff/DigitalOcean_logo.svg" width="192x" /></p>
<p align="center">
<!-- prow build badge, godoc, and go report card-->
</a> <a href="https://pkg.go.dev/sigs.k8s.io/cluster-api-provider-digitalocean"><img src="https://pkg.go.dev/badge/sigs.k8s.io/cluster-api-provider-digitalocean.svg" alt="Go Reference"></a> <a href="https://goreportcard.com/report/sigs.k8s.io/cluster-api-provider-digitalocean"><img alt="Go Report Card" src="https://goreportcard.com/badge/sigs.k8s.io/cluster-api-provider-digitalocean" /></a></p>

------

Kubernetes-native declarative infrastructure for DigitalOcean.

## What is the Cluster API Provider DigitalOcean

The [Cluster API][cluster_api] brings
declarative, Kubernetes-style APIs to cluster creation, configuration and
management.

The API itself is shared across multiple cloud providers allowing for true DigitalOcean
hybrid deployments of Kubernetes. It is built atop the lessons learned from
previous cluster managers such as [kops][kops] and
[kubicorn][kubicorn].

## Project Status

This project is currently a work-in-progress, in an Alpha state, so it may not be production ready. There is no backwards-compatibility guarantee at this point. For more details on the roadmap and upcoming features, check out [the project's issue tracker on GitHub][issue].

## Launching a Kubernetes cluster on DigitalOcean

Check out the [getting started guide](./docs/getting-started.md) for launching a cluster on DigitalOcean.

To manage the cluster's load balancer and DNS yourself, see [externally managed cluster infrastructure](./docs/externally-managed-infrastructure.md).

## Features

- Native Kubernetes manifests and API
- Support for single and multi-node control plane clusters
- Choice of Linux distribution (as long as a current [cloud-init](https://cloudinit.readthedocs.io/en/latest/topics/examples.html) is available)

------

## Compatibility with Cluster API and Kubernetes Versions

Each CAPDO minor release is built on, and tested with, one Cluster API minor release:

| CAPDO        | Cluster API         | Contract                | Management cluster Kubernetes | Workload cluster Kubernetes |
|--------------|---------------------|-------------------------|-------------------------------|-----------------------------|
| v1.7         | v1.14               | v1beta1 [^contract]     | v1.33 to v1.37                | v1.31 to v1.37              |
| v1.6         | v1.6                | v1beta1                 | v1.25 to v1.29                | v1.24 to v1.29              |
| v1.0 to v1.5 | the same minor (v1.0 to v1.5) | v1beta1       | no longer supported           | no longer supported         |

[^contract]: Cluster API v1.14 implements the v1beta2 contract and still accepts v1beta1 providers. Cluster API
    plans to drop that compatibility in v1.16.

The Kubernetes ranges are the ones the Cluster API version supports. Workload clusters also need a DigitalOcean
image for their Kubernetes version (see [docs/images.md](docs/images.md)).

[docs/release-policy.md](docs/release-policy.md) says which releases get fixes and how fixes are backported.

To upgrade a management cluster from CAPDO v1.6 to v1.7, follow [docs/upgrading.md](docs/upgrading.md): Cluster API
has to be upgraded in steps first.

[capi-versions]: https://cluster-api.sigs.k8s.io/reference/versions

**NOTE:** As the versioning for this project is tied to the versioning of Cluster API, future modifications to this policy may be made to more closely align with other providers in the Cluster API ecosystem.


## Documentation

Documentation is in the `/docs` directory.

## Getting involved and contributing

More about development and contributing practices can be found in [`CONTRIBUTING.md`](./CONTRIBUTING.md).

<!-- References -->

[prow]: https://go.k8s.io/bot-commands
[issue]: https://github.com/kubernetes-sigs/cluster-api-provider-digitalocean/issues
[new_issue]: https://github.com/kubernetes-sigs/cluster-api-provider-digitalocean/issues/new
[good_first_issue]: https://github.com/kubernetes-sigs/cluster-api-provider-digitalocean/issues?q=is%3Aissue+is%3Aopen+sort%3Aupdated-desc+label%3A%22good+first+issue%22
[cluster_api]: https://github.com/kubernetes-sigs/cluster-api
[kops]: https://github.com/kubernetes/kops
[kubicorn]: http://kubicorn.io/
[tilt]: https://tilt.dev
[cluster_api_tilt]: https://master.cluster-api.sigs.k8s.io/developer/tilt.html
