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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"

	"sigs.k8s.io/cluster-api/api/deprecated/errors" //nolint:staticcheck
	"sigs.k8s.io/controller-runtime/pkg/client"

	infrav1alpha4 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1alpha4"
	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta1"
	infrav1beta2 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

// The controllers and webhooks use v1beta2, while clients can still use v1beta1. These specs check, against a
// real API server, that nothing gets lost on the way and that v1beta1 requests reach the webhooks.
var _ = Describe("API version conversion", func() {
	ctx := context.Background()

	It("keeps the status written through v1beta1", func() {
		m := &infrav1.DOMachine{
			ObjectMeta: metav1.ObjectMeta{Name: "conversion", Namespace: "default"},
			Spec: infrav1.DOMachineSpec{
				Size:    "s-2vcpu-2gb",
				Image:   intstr.FromInt32(1),
				SSHKeys: []intstr.IntOrString{intstr.FromInt32(1)},
			},
		}
		Expect(k8sClient.Create(ctx, m)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, m)).To(Succeed()) })
		key := client.ObjectKeyFromObject(m)

		By("setting ready and a terminal failure through v1beta1")
		patch := client.MergeFrom(m.DeepCopy())
		m.Status.Ready = true
		m.Status.FailureReason = ptr.To(errors.UpdateMachineError)
		m.Status.FailureMessage = ptr.To("boom")
		Expect(k8sClient.Status().Patch(ctx, m, patch)).To(Succeed())

		hub := &infrav1beta2.DOMachine{}
		Expect(k8sClient.Get(ctx, key, hub)).To(Succeed())
		Expect(hub.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
		Expect(hub.Status.Deprecated.V1Beta1.FailureMessage).To(HaveValue(Equal("boom")))

		By("setting a condition through v1beta2, then changing the status through v1beta1")
		hubPatch := client.MergeFrom(hub.DeepCopy())
		meta.SetStatusCondition(&hub.Status.Conditions, metav1.Condition{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Ready"})
		Expect(k8sClient.Status().Patch(ctx, hub, hubPatch)).To(Succeed())

		Expect(k8sClient.Get(ctx, key, m)).To(Succeed())
		Expect(m.Status.Ready).To(BeTrue())
		Expect(m.Status.FailureReason).To(HaveValue(Equal(errors.UpdateMachineError)))
		m.Status.InstanceStatus = ptr.To(infrav1.DOResourceStatusRunning)
		Expect(k8sClient.Status().Update(ctx, m)).To(Succeed())

		Expect(k8sClient.Get(ctx, key, hub)).To(Succeed())
		Expect(meta.IsStatusConditionTrue(hub.Status.Conditions, "Ready")).To(BeTrue())
		Expect(hub.Status.InstanceStatus).To(HaveValue(Equal(infrav1beta2.DOResourceStatusRunning)))
		Expect(hub.Status.Deprecated.V1Beta1.FailureMessage).To(HaveValue(Equal("boom")))
	})

	It("accepts a v1beta1 DOCluster without an endpoint and serves it as v1beta2", func() {
		c := &infrav1.DOCluster{
			ObjectMeta: metav1.ObjectMeta{Name: "conversion", Namespace: "default"},
			Spec:       infrav1.DOClusterSpec{Region: "nyc1"},
		}
		Expect(k8sClient.Create(ctx, c)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, c)).To(Succeed()) })

		By("updating it through v1beta2, which rejects an empty endpoint")
		hub := &infrav1beta2.DOCluster{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(c), hub)).To(Succeed())
		Expect(hub.Spec.ControlPlaneEndpoint.IsZero()).To(BeTrue())
		hub.Labels = map[string]string{"updated": "true"}
		Expect(k8sClient.Update(ctx, hub)).To(Succeed())
	})

	It("converts a DOClusterTemplate", func() {
		t := &infrav1.DOClusterTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: "conversion", Namespace: "default"},
			Spec: infrav1.DOClusterTemplateSpec{Template: infrav1.DOClusterTemplateResource{
				Spec: infrav1.DOClusterSpec{Region: "nyc1"},
			}},
		}
		Expect(k8sClient.Create(ctx, t)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, t)).To(Succeed()) })

		hub := &infrav1beta2.DOClusterTemplate{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(t), hub)).To(Succeed())
		Expect(hub.Spec.Template.Spec.Region).To(Equal("nyc1"))
	})

	It("defaults and validates v1beta1 requests with the v1beta2 webhooks", func() {
		m := &infrav1.DOMachine{
			ObjectMeta: metav1.ObjectMeta{Name: "webhooks", Namespace: "default"},
			Spec: infrav1.DOMachineSpec{
				Size:    "s-2vcpu-2gb",
				Image:   intstr.FromInt32(1),
				SSHKeys: []intstr.IntOrString{intstr.FromInt32(1)},
			},
		}
		Expect(k8sClient.Create(ctx, m)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, m)).To(Succeed()) })
		Expect(m.Spec.PublicNetworking).To(HaveValue(BeTrue()))

		By("changing a mutable field")
		m.Spec.AdditionalTags = infrav1.Tags{"extra"}
		Expect(k8sClient.Update(ctx, m)).To(Succeed())

		By("changing an immutable field")
		m.Spec.Size = "s-4vcpu-8gb"
		err := k8sClient.Update(ctx, m)
		Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got %v", err)
		Expect(err).To(MatchError(ContainSubstring("cannot be modified")))
	})

	It("no longer serves v1alpha4", func() {
		err := k8sClient.List(ctx, &infrav1alpha4.DOMachineList{})
		Expect(meta.IsNoMatchError(err)).To(BeTrue(), "got %v", err)
	})
})
