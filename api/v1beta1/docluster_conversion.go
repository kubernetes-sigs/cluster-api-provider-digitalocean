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
	apiconversion "k8s.io/apimachinery/pkg/conversion"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

// ConvertTo converts this DOCluster to the Hub version (v1beta2).
func (src *DOCluster) ConvertTo(dstRaw conversion.Hub) error { // nolint
	dst := dstRaw.(*infrav1.DOCluster)
	if err := Convert_v1beta1_DOCluster_To_v1beta2_DOCluster(src, dst, nil); err != nil {
		return err
	}

	// Manually restore data that v1beta1 can't represent.
	restored := &infrav1.DOCluster{}
	ok, err := utilconversion.UnmarshalData(src, restored)
	if err != nil {
		return err
	}
	if ok {
		dst.Status.Conditions = restored.Status.Conditions
	}

	// v1beta1 can't tell an unset provisioned from false.
	clusterv1.Convert_bool_To_Pointer_bool(src.Status.Ready, ok, restored.Status.Initialization.Provisioned, &dst.Status.Initialization.Provisioned)

	return nil
}

// ConvertFrom converts from the Hub version (v1beta2) to this version.
func (dst *DOCluster) ConvertFrom(srcRaw conversion.Hub) error { // nolint
	src := srcRaw.(*infrav1.DOCluster)
	if err := Convert_v1beta2_DOCluster_To_v1beta1_DOCluster(src, dst, nil); err != nil {
		return err
	}

	// Preserve Hub data on down-conversion.
	return utilconversion.MarshalData(src, dst)
}

// Convert_v1beta1_DOClusterStatus_To_v1beta2_DOClusterStatus converts the v1beta1 status to the Hub version.
// ConvertTo sets initialization.provisioned, because that needs the restored object.
func Convert_v1beta1_DOClusterStatus_To_v1beta2_DOClusterStatus(in *DOClusterStatus, out *infrav1.DOClusterStatus, s apiconversion.Scope) error { // nolint
	return autoConvert_v1beta1_DOClusterStatus_To_v1beta2_DOClusterStatus(in, out, s)
}

// Convert_v1beta2_DOClusterStatus_To_v1beta1_DOClusterStatus converts the Hub version of the status to v1beta1.
func Convert_v1beta2_DOClusterStatus_To_v1beta1_DOClusterStatus(in *infrav1.DOClusterStatus, out *DOClusterStatus, s apiconversion.Scope) error { // nolint
	if err := autoConvert_v1beta2_DOClusterStatus_To_v1beta1_DOClusterStatus(in, out, s); err != nil {
		return err
	}

	out.Ready = ptr.Deref(in.Initialization.Provisioned, false)

	return nil
}
