/*
Copyright 2021 The Kubernetes Authors.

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

package v1alpha4

import (
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	infrav1beta1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta1"
)

// ConvertTo converts this DOMachineTemplate to the Hub version (v1beta2), going through v1beta1.
func (src *DOMachineTemplate) ConvertTo(dstRaw conversion.Hub) error { // nolint
	tmp := &infrav1beta1.DOMachineTemplate{}
	if err := Convert_v1alpha4_DOMachineTemplate_To_v1beta1_DOMachineTemplate(src, tmp, nil); err != nil {
		return err
	}
	return tmp.ConvertTo(dstRaw)
}

// ConvertFrom converts from the Hub version (v1beta2) to this version, going through v1beta1.
func (dst *DOMachineTemplate) ConvertFrom(srcRaw conversion.Hub) error { // nolint
	tmp := &infrav1beta1.DOMachineTemplate{}
	if err := tmp.ConvertFrom(srcRaw); err != nil {
		return err
	}
	return Convert_v1beta1_DOMachineTemplate_To_v1alpha4_DOMachineTemplate(tmp, dst, nil)
}
