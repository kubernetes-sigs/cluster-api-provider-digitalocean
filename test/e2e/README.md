# E2E Test

This document is to help developers understand how to run e2e tests for CAPDO.

## Requirements

In order to run the e2e tests the following requirements must be met:

* [Ginkgo](https://github.com/onsi/ginkgo)
* [Docker](https://www.docker.com/)
* [Kind](https://github.com/kubernetes-sigs/kind) v0.7.0+

### Environment variables

The first step to running the e2e tests is setting up the required environment variables:

| Environment variable              | Description                                                                                           |
| --------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `DIGITALOCEAN_ACCESS_TOKEN`       | The DigitalOcean API V2 access token                                                                  |
| `DO_CONTROL_PLANE_MACHINE_IMAGE`  | The DigitalOcean Image id or slug                                                                     |
| `DO_NODE_MACHINE_IMAGE`           | The DigitalOcean Image id or slug                                                                     |
| `DO_SSH_KEY_FINGERPRINT`          | The ssh key id or fingerprint (Should be already registered in the DigitalOcean Account)

### Running e2e test

In the root project directory run:

```
make test-e2e
```

### Running the clusterctl upgrade test

This test installs CAPDO v1.6.0 on Cluster API v1.6 in a kind management cluster, creates a workload cluster,
then follows [docs/upgrading.md](../../docs/upgrading.md): it upgrades Cluster API to v1.9, v1.12 and the current
version, then upgrades CAPDO to the version built from this branch. After each step it checks the workload cluster
and scales its MachineDeployment. It runs only in the CI config, because it needs the DigitalOcean image set in
`KUBERNETES_IMAGE_CLUSTERCTL_UPGRADE`:

```
make test-e2e E2E_CONF_FILE=$(pwd)/test/e2e/config/digitalocean-ci.yaml GINKGO_FOCUS='\[ClusterctlUpgrade\]' GINKGO_NODES=1
```

### Running Conformance test

In the root project directory run:

```
make test-conformance
```
