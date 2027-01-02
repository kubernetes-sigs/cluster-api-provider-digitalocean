/*
Copyright 2027 The Kubernetes Authors.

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

package controller

import (
	"context"
	"testing"

	"github.com/digitalocean/godo"
	. "github.com/onsi/gomega"
	"go.uber.org/mock/gomock"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/services/computesenhanced/mock_computesenhanced"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors" //nolint:staticcheck
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// A droplet in an unexpected state is a terminal failure: it is persisted, and later reconciles
// leave the machine alone.
func TestDOMachineReconciler_StopsAfterTerminalFailure(t *testing.T) {
	g := NewWithT(t)
	ctx := context.Background()
	t.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "super-secret-token")

	scheme, err := setupScheme()
	g.Expect(err).NotTo(HaveOccurred())

	cluster := newCluster("test-cluster")
	cluster.Status.Initialization.InfrastructureProvisioned = ptr.To(true)
	machine := newMachineWithInfrastructureRef(cluster.Name, "my-machine")
	machine.Spec.Bootstrap.DataSecretName = ptr.To("bootstrap-data")
	doCluster := &infrav1.DOCluster{ObjectMeta: metav1.ObjectMeta{Name: cluster.Name, Namespace: namespace}}
	doMachine := &infrav1.DOMachine{
		ObjectMeta: metav1.ObjectMeta{Name: machine.Name, Namespace: namespace},
		Spec:       infrav1.DOMachineSpec{ProviderID: ptr.To("digitalocean://123456")},
	}

	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(doCluster, doMachine).
		WithStatusSubresource(&infrav1.DOMachine{}).
		Build()

	// Only the first reconcile may look at the droplet.
	droplets := mock_computesenhanced.NewMockDropletsService(gomock.NewController(t))
	droplets.EXPECT().Get(gomock.Any(), 123456).Times(1).
		Return(&godo.Droplet{ID: 123456, Status: "off", Networks: &godo.Networks{
			V4: []godo.NetworkV4{
				{IPAddress: "10.0.0.2", Type: "private"},
				{IPAddress: "203.0.113.10", Type: "public"},
			},
		}}, nil, nil)

	r := &DOMachineReconciler{Client: c, Recorder: record.NewFakeRecorder(10)}
	for range 2 {
		current := &infrav1.DOMachine{}
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(doMachine), current)).To(Succeed())

		clusterScope, err := scope.NewClusterScope(scope.ClusterScopeParams{
			DOClients: scope.DOClients{Droplets: droplets},
			Client:    c,
			Cluster:   cluster,
			DOCluster: doCluster,
		})
		g.Expect(err).NotTo(HaveOccurred())
		machineScope, err := scope.NewMachineScope(scope.MachineScopeParams{
			Client:    c,
			Cluster:   cluster,
			Machine:   machine,
			DOCluster: doCluster,
			DOMachine: current,
		})
		g.Expect(err).NotTo(HaveOccurred())

		_, err = r.reconcile(ctx, machineScope, clusterScope)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(machineScope.Close()).To(Succeed())
	}

	got := &infrav1.DOMachine{}
	g.Expect(c.Get(ctx, client.ObjectKeyFromObject(doMachine), got)).To(Succeed())
	g.Expect(got.Status.Initialization.Provisioned).To(BeNil())
	g.Expect(got.Status.Deprecated.V1Beta1.FailureReason).To(HaveValue(Equal(capierrors.UpdateMachineError))) //nolint:staticcheck // Kept until v1beta1 is removed.
	g.Expect(got.Status.Deprecated.V1Beta1.FailureMessage).To(HaveValue(ContainSubstring(`"off"`)))           //nolint:staticcheck // Kept until v1beta1 is removed.
}
