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
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

// ConvertTo converts this DOClusterTemplate to the Hub version (v1beta2).
func (src *DOClusterTemplate) ConvertTo(dstRaw conversion.Hub) error { // nolint
	return Convert_v1beta1_DOClusterTemplate_To_v1beta2_DOClusterTemplate(src, dstRaw.(*infrav1.DOClusterTemplate), nil)
}

// ConvertFrom converts from the Hub version (v1beta2) to this version.
func (dst *DOClusterTemplate) ConvertFrom(srcRaw conversion.Hub) error { // nolint
	return Convert_v1beta2_DOClusterTemplate_To_v1beta1_DOClusterTemplate(srcRaw.(*infrav1.DOClusterTemplate), dst, nil)
}
