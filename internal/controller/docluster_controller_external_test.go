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

	. "github.com/onsi/gomega"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"

	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

func TestDOClusterReconciler_ExternallyManaged(t *testing.T) {
	// The scopes build a godo client from these. The URL makes sure every DigitalOcean API call
	// fails, so a reconcile that reaches the API returns an error.
	t.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "fake-token")
	t.Setenv("DIGITALOCEAN_API_URL", "http://127.0.0.1:1")

	const clusterName = "external-cluster"
	externallyManaged := map[string]string{clusterv1beta2.ManagedByAnnotation: ""}

	newDOCluster := func(annotations map[string]string) *infrav1.DOCluster {
		return &infrav1.DOCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:        clusterName,
				Namespace:   namespace,
				Annotations: annotations,
				OwnerReferences: []metav1.OwnerReference{{
					APIVersion: clusterv1beta2.GroupVersion.String(),
					Kind:       "Cluster",
					Name:       clusterName,
				}},
			},
			Spec: infrav1.DOClusterSpec{Region: "nyc1"},
		}
	}

	reconcileDOCluster := func(g *WithT, objs ...client.Object) (client.Client, error) {
		scheme, err := setupScheme()
		g.Expect(err).NotTo(HaveOccurred())
		c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).
			WithStatusSubresource(&infrav1.DOCluster{}).Build()
		r := &DOClusterReconciler{Client: c, Recorder: record.NewFakeRecorder(10)}
		_, err = r.Reconcile(context.Background(), reconcile.Request{
			NamespacedName: client.ObjectKey{Namespace: namespace, Name: clusterName},
		})
		return c, err
	}

	t.Run("not externally managed: CAPDO adds its finalizer and calls the DigitalOcean API", func(t *testing.T) {
		g := NewWithT(t)
		c, err := reconcileDOCluster(g, newCluster(clusterName), newDOCluster(nil))
		g.Expect(err).To(HaveOccurred(), "expected the load balancer lookup to fail against the fake API URL")

		got := &infrav1.DOCluster{}
		g.Expect(c.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: clusterName}, got)).To(Succeed())
		g.Expect(controllerutil.ContainsFinalizer(got, infrav1.ClusterFinalizer)).To(BeTrue())
	})

	t.Run("externally managed: nothing is created and the status is left alone", func(t *testing.T) {
		g := NewWithT(t)
		c, err := reconcileDOCluster(g, newCluster(clusterName), newDOCluster(externallyManaged))
		g.Expect(err).NotTo(HaveOccurred())

		got := &infrav1.DOCluster{}
		g.Expect(c.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: clusterName}, got)).To(Succeed())
		g.Expect(got.Finalizers).To(BeEmpty())
		g.Expect(got.Status.Initialization.Provisioned).To(BeNil())
		g.Expect(got.Spec.ControlPlaneEndpoint.Host).To(BeEmpty())
		g.Expect(got.Status.Network.APIServerLoadbalancersRef.ResourceID).To(BeEmpty())
	})

	t.Run("externally managed without an owner Cluster yet: skipped without an error", func(t *testing.T) {
		g := NewWithT(t)
		doCluster := newDOCluster(externallyManaged)
		doCluster.OwnerReferences = nil
		_, err := reconcileDOCluster(g, doCluster)
		g.Expect(err).NotTo(HaveOccurred())
	})

	t.Run("externally managed and deleted: the finalizer is removed without calling the DigitalOcean API", func(t *testing.T) {
		g := NewWithT(t)
		doCluster := newDOCluster(externallyManaged)
		doCluster.Finalizers = []string{infrav1.ClusterFinalizer}
		// A load balancer CAPDO would otherwise look up, and fail to reach, before deleting it.
		doCluster.Status.Network.APIServerLoadbalancersRef.ResourceID = "lb-123"
		now := metav1.Now()
		doCluster.DeletionTimestamp = &now

		c, err := reconcileDOCluster(g, newCluster(clusterName), doCluster)
		g.Expect(err).NotTo(HaveOccurred())

		// With its last finalizer gone, the object is deleted.
		err = c.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: clusterName}, &infrav1.DOCluster{})
		g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "expected the DOCluster to be gone, got %v", err)
	})
}
