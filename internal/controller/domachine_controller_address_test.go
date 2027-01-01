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
	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// A droplet response without network data must not put the DOMachine in a terminal
// error state: the next reconcile has to pick the machine up again.
func TestDOMachineReconciler_RecoversFromMissingDropletNetworks(t *testing.T) {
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

	droplets := mock_computesenhanced.NewMockDropletsService(gomock.NewController(t))
	gomock.InOrder(
		droplets.EXPECT().Get(gomock.Any(), 123456).
			Return(&godo.Droplet{ID: 123456, Status: "active"}, nil, nil),
		droplets.EXPECT().Get(gomock.Any(), 123456).
			Return(&godo.Droplet{ID: 123456, Status: "active", Networks: &godo.Networks{
				V4: []godo.NetworkV4{{IPAddress: "10.0.0.2", Type: "private"}},
			}}, nil, nil),
		droplets.EXPECT().Get(gomock.Any(), 123456).
			Return(&godo.Droplet{ID: 123456, Status: "active", Networks: &godo.Networks{
				V4: []godo.NetworkV4{
					{IPAddress: "10.0.0.2", Type: "private"},
					{IPAddress: "203.0.113.10", Type: "public"},
				},
			}}, nil, nil),
	)

	r := &DOMachineReconciler{Client: c, Recorder: record.NewFakeRecorder(10)}

	// reconcile loads the DOMachine, reconciles it and persists the result, like Reconcile does.
	reconcile := func() (*infrav1.DOMachine, error) {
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

		_, reconcileErr := r.reconcile(ctx, machineScope, clusterScope)
		g.Expect(machineScope.Close()).To(Succeed())

		persisted := &infrav1.DOMachine{}
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(doMachine), persisted)).To(Succeed())
		return persisted, reconcileErr
	}

	got, err := reconcile()
	g.Expect(err).To(HaveOccurred(), "the error must be returned so the reconcile is retried")
	g.Expect(got.Status.Deprecated).To(BeNil())
	g.Expect(got.Status.Initialization.Provisioned).To(BeNil())

	got, err = reconcile()
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.Status.Initialization.Provisioned).To(BeNil(), "the public address is still missing")
	g.Expect(got.Status.Addresses).To(ConsistOf(
		clusterv1beta2.MachineAddress{Type: clusterv1beta2.MachineInternalIP, Address: "10.0.0.2"},
	))

	got, err = reconcile()
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
	g.Expect(got.Status.Addresses).To(ConsistOf(
		clusterv1beta2.MachineAddress{Type: clusterv1beta2.MachineInternalIP, Address: "10.0.0.2"},
		clusterv1beta2.MachineAddress{Type: clusterv1beta2.MachineExternalIP, Address: "203.0.113.10"},
	))
}
