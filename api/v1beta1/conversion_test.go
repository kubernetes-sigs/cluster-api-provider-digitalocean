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

package v1beta1

import (
	"encoding/json"
	"testing"

	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/api/apitesting/fuzzer"
	"k8s.io/apimachinery/pkg/runtime"
	runtimeserializer "k8s.io/apimachinery/pkg/runtime/serializer"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/cluster-api/api/deprecated/errors" //nolint:staticcheck
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/randfill"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

// TestFuzzyConversion checks that converting between v1beta1 and the v1beta2 hub
// is lossless in both directions (hub -> spoke -> hub and spoke -> hub -> spoke).
func TestFuzzyConversion(t *testing.T) {
	g := NewWithT(t)
	scheme := runtime.NewScheme()
	g.Expect(AddToScheme(scheme)).To(Succeed())
	g.Expect(infrav1.AddToScheme(scheme)).To(Succeed())

	t.Run("for DOCluster", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme: scheme,
		Hub:    &infrav1.DOCluster{},
		Spoke:  &DOCluster{},
	}))

	t.Run("for DOClusterTemplate", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme: scheme,
		Hub:    &infrav1.DOClusterTemplate{},
		Spoke:  &DOClusterTemplate{},
	}))

	t.Run("for DOMachine", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme: scheme,
		Hub:    &infrav1.DOMachine{},
		Spoke:  &DOMachine{},
		FuzzerFuncs: []fuzzer.FuzzerFuncs{func(_ runtimeserializer.CodecFactory) []any {
			return []any{hubDOMachineStatus}
		}},
	}))

	t.Run("for DOMachineTemplate", utilconversion.FuzzTestFunc(utilconversion.FuzzTestFuncInput{
		Scheme: scheme,
		Hub:    &infrav1.DOMachineTemplate{},
		Spoke:  &DOMachineTemplate{},
	}))
}

// hubDOMachineStatus drops deprecated structs without any value in them. The conversion doesn't keep those.
func hubDOMachineStatus(in *infrav1.DOMachineStatus, c randfill.Continue) {
	c.FillNoCustom(in)

	if d := in.Deprecated; d != nil && (d.V1Beta1 == nil || *d.V1Beta1 == (infrav1.DOMachineV1Beta1DeprecatedStatus{})) {
		in.Deprecated = nil
	}
}

func TestDOClusterEmptyControlPlaneEndpointIsUnset(t *testing.T) {
	g := NewWithT(t)

	hub := &infrav1.DOCluster{}
	g.Expect((&DOCluster{Spec: DOClusterSpec{Region: "nyc1"}}).ConvertTo(hub)).To(Succeed())

	// The v1beta2 APIEndpoint must have at least one property, so an empty one has to be left out.
	data, err := json.Marshal(hub)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(string(data)).NotTo(ContainSubstring("controlPlaneEndpoint"))
	g.Expect(string(data)).NotTo(ContainSubstring("initialization"))
}

func TestReadyConvertsToProvisioned(t *testing.T) {
	for _, tt := range []struct {
		name        string
		provisioned *bool
		ready       bool
		want        *bool
	}{
		{name: "unset stays unset", provisioned: nil, ready: false, want: nil},
		{name: "false stays false", provisioned: ptr.To(false), ready: false, want: ptr.To(false)},
		{name: "true stays true", provisioned: ptr.To(true), ready: true, want: ptr.To(true)},
		{name: "a v1beta1 client sets ready", provisioned: nil, ready: true, want: ptr.To(true)},
		{name: "a v1beta1 client clears ready", provisioned: ptr.To(true), ready: false, want: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)

			c := &DOCluster{}
			g.Expect(c.ConvertFrom(&infrav1.DOCluster{Status: infrav1.DOClusterStatus{
				Initialization: infrav1.DOClusterInitializationStatus{Provisioned: tt.provisioned},
			}})).To(Succeed())
			g.Expect(c.Status.Ready).To(Equal(ptr.Deref(tt.provisioned, false)))
			c.Status.Ready = tt.ready
			gotCluster := &infrav1.DOCluster{}
			g.Expect(c.ConvertTo(gotCluster)).To(Succeed())
			g.Expect(gotCluster.Status.Initialization.Provisioned).To(Equal(tt.want))

			m := &DOMachine{}
			g.Expect(m.ConvertFrom(&infrav1.DOMachine{Status: infrav1.DOMachineStatus{
				Initialization: infrav1.DOMachineInitializationStatus{Provisioned: tt.provisioned},
			}})).To(Succeed())
			g.Expect(m.Status.Ready).To(Equal(ptr.Deref(tt.provisioned, false)))
			m.Status.Ready = tt.ready
			gotMachine := &infrav1.DOMachine{}
			g.Expect(m.ConvertTo(gotMachine)).To(Succeed())
			g.Expect(gotMachine.Status.Initialization.Provisioned).To(Equal(tt.want))
		})
	}
}

func TestDOMachineFailureIsKeptAndCanBeCleared(t *testing.T) {
	g := NewWithT(t)

	hub := &infrav1.DOMachine{}
	g.Expect((&DOMachine{Status: DOMachineStatus{
		FailureReason:  ptr.To(errors.UpdateMachineError),
		FailureMessage: ptr.To("boom"),
	}}).ConvertTo(hub)).To(Succeed())
	g.Expect(hub.Status.Deprecated.V1Beta1.FailureReason).To(HaveValue(Equal(errors.UpdateMachineError)))
	g.Expect(hub.Status.Deprecated.V1Beta1.FailureMessage).To(HaveValue(Equal("boom")))

	m := &DOMachine{}
	g.Expect(m.ConvertFrom(hub)).To(Succeed())
	g.Expect(m.Status.FailureReason).To(HaveValue(Equal(errors.UpdateMachineError)))
	g.Expect(m.Status.FailureMessage).To(HaveValue(Equal("boom")))

	// The data annotation still holds the failure. It must not come back once v1beta1 clears it.
	m.Status.FailureReason, m.Status.FailureMessage = nil, nil
	hub = &infrav1.DOMachine{}
	g.Expect(m.ConvertTo(hub)).To(Succeed())
	g.Expect(hub.Status.Deprecated).To(BeNil())
}
