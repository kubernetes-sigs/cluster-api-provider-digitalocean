//go:build e2e
// +build e2e

/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package e2e

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	capi_e2e "sigs.k8s.io/cluster-api/test/e2e"
)

const (
	// KubernetesVersionClusterctlUpgrade is the Kubernetes version of the kind management cluster and the
	// workload cluster in the clusterctl upgrade test.
	KubernetesVersionClusterctlUpgrade = "KUBERNETES_VERSION_CLUSTERCTL_UPGRADE"
	// KubernetesImageClusterctlUpgrade is the DigitalOcean image for KubernetesVersionClusterctlUpgrade.
	KubernetesImageClusterctlUpgrade = "KUBERNETES_IMAGE_CLUSTERCTL_UPGRADE"
	// CAPIVersionClusterctlUpgradeTo and CAPDOVersionClusterctlUpgradeTo are the versions the last step
	// upgrades to. They must match provider versions in the e2e config.
	CAPIVersionClusterctlUpgradeTo  = "CAPI_VERSION_CLUSTERCTL_UPGRADE_TO"
	CAPDOVersionClusterctlUpgradeTo = "CAPDO_VERSION_CLUSTERCTL_UPGRADE_TO"

	clusterctlBinaryURL = "https://github.com/kubernetes-sigs/cluster-api/releases/download/%s/clusterctl-{OS}-{ARCH}"
)

// capiStep returns an upgrade of the core, kubeadm bootstrap and kubeadm control plane providers to
// version, using the clusterctl binary of that version.
func capiStep(version string) capi_e2e.ClusterctlUpgradeSpecInputUpgrade {
	return capi_e2e.ClusterctlUpgradeSpecInputUpgrade{
		WithBinary:            fmt.Sprintf(clusterctlBinaryURL, version),
		CoreProvider:          "cluster-api:" + version,
		BootstrapProviders:    []string{"kubeadm:" + version},
		ControlPlaneProviders: []string{"kubeadm:" + version},
	}
}

// This test follows docs/upgrading.md. Cluster API supports upgrading at most three minor versions at a
// time, so the core providers go v1.6 -> v1.9 -> v1.12 -> v1.14 with CAPDO v1.6.0 installed, then CAPDO
// is upgraded to the version built from this branch. After each step the spec checks that the workload
// cluster still works and scales its MachineDeployment.
var _ = Describe("When upgrading from CAPDO v1.6 with clusterctl [ClusterctlUpgrade]", func() {
	BeforeEach(func() {
		Expect(e2eConfig.Variables).To(HaveKey(KubernetesVersionClusterctlUpgrade))
		Expect(e2eConfig.Variables).To(HaveKey(KubernetesImageClusterctlUpgrade))
		Expect(e2eConfig.Variables).To(HaveKey(CAPIVersionClusterctlUpgradeTo))
		Expect(e2eConfig.Variables).To(HaveKey(CAPDOVersionClusterctlUpgradeTo))
	})

	AfterEach(func() {
		redactLogs(e2eConfig.MustGetVariable)
	})

	capi_e2e.ClusterctlUpgradeSpec(context.TODO(), func() capi_e2e.ClusterctlUpgradeSpecInput {
		kubernetesVersion := e2eConfig.MustGetVariable(KubernetesVersionClusterctlUpgrade)
		latestCAPI := e2eConfig.MustGetVariable(CAPIVersionClusterctlUpgradeTo)
		latestCAPDO := e2eConfig.MustGetVariable(CAPDOVersionClusterctlUpgradeTo)

		return capi_e2e.ClusterctlUpgradeSpecInput{
			E2EConfig:             e2eConfig,
			ClusterctlConfigPath:  clusterctlConfigPath,
			BootstrapClusterProxy: bootstrapClusterProxy,
			ArtifactFolder:        artifactFolder,
			SkipCleanup:           skipCleanup,

			// CAPI v1.6 and v1.14 have no management cluster Kubernetes version in common, so the
			// management cluster runs on kind with a version that works with both in practice.
			UseKindForManagementCluster: true,
			InitWithKubernetesVersion:   kubernetesVersion,
			WorkloadKubernetesVersion:   kubernetesVersion,

			InitWithBinary:                  fmt.Sprintf(clusterctlBinaryURL, "v1.6.8"),
			InitWithCoreProvider:            "cluster-api:v1.6.8",
			InitWithBootstrapProviders:      []string{"kubeadm:v1.6.8"},
			InitWithControlPlaneProviders:   []string{"kubeadm:v1.6.8"},
			InitWithInfrastructureProviders: []string{"digitalocean:v1.6.0"},
			WorkloadFlavor:                  "clusterctl-upgrade",

			Upgrades: []capi_e2e.ClusterctlUpgradeSpecInputUpgrade{
				capiStep("v1.9.11"),
				capiStep("v1.12.11"),
				{
					CoreProvider:            "cluster-api:" + latestCAPI,
					BootstrapProviders:      []string{"kubeadm:" + latestCAPI},
					ControlPlaneProviders:   []string{"kubeadm:" + latestCAPI},
					InfrastructureProviders: []string{"digitalocean:" + latestCAPDO},
				},
			},
		}
	})
})
