/*
Copyright 2020 The Kubernetes Authors.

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

// Package scope implement the scope for the DO Cluster when doing the reconciliation process.
package scope

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-logr/logr"
	"github.com/pkg/errors"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2/klogr"
	"k8s.io/utils/ptr"

	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors" //nolint:staticcheck
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/controller-runtime/pkg/client"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
)

// MachineScopeParams defines the input parameters used to create a new MachineScope.
type MachineScopeParams struct {
	DOClients
	Client             client.Client
	Logger             logr.Logger
	Cluster            *clusterv1beta2.Cluster
	Machine            *clusterv1beta2.Machine
	DOCluster          *infrav1.DOCluster
	DOMachine          *infrav1.DOMachine
	EnableAntiAffinity bool
}

// NewMachineScope creates a new MachineScope from the supplied parameters.
// This is meant to be called for each reconcile iteration
// both DOClusterReconciler and DOMachineReconciler.
func NewMachineScope(params MachineScopeParams) (*MachineScope, error) {
	if params.Client == nil {
		return nil, errors.New("Client is required when creating a MachineScope")
	}
	if params.Machine == nil {
		return nil, errors.New("Machine is required when creating a MachineScope")
	}
	if params.Cluster == nil {
		return nil, errors.New("Cluster is required when creating a MachineScope")
	}
	if params.DOCluster == nil {
		return nil, errors.New("DOCluster is required when creating a MachineScope")
	}
	if params.DOMachine == nil {
		return nil, errors.New("DOMachine is required when creating a MachineScope")
	}

	if params.Logger == (logr.Logger{}) {
		params.Logger = klogr.New() //nolint:staticcheck
	}

	helper, err := patch.NewHelper(params.DOMachine, params.Client)
	if err != nil {
		return nil, errors.Wrap(err, "failed to init patch helper")
	}
	return &MachineScope{
		client:             params.Client,
		Cluster:            params.Cluster,
		Machine:            params.Machine,
		DOCluster:          params.DOCluster,
		DOMachine:          params.DOMachine,
		EnableAntiAffinity: params.EnableAntiAffinity,
		Logger:             params.Logger,
		patchHelper:        helper,
	}, nil
}

// MachineScope defines a scope defined around a machine and its cluster.
type MachineScope struct {
	logr.Logger
	client      client.Client
	patchHelper *patch.Helper

	Cluster            *clusterv1beta2.Cluster
	Machine            *clusterv1beta2.Machine
	DOCluster          *infrav1.DOCluster
	DOMachine          *infrav1.DOMachine
	EnableAntiAffinity bool
}

// Close the MachineScope by updating the machine spec, machine status.
func (m *MachineScope) Close() error {
	return m.patchHelper.Patch(context.TODO(), m.DOMachine)
}

// Name returns the DOMachine name.
func (m *MachineScope) Name() string {
	return m.DOMachine.Name
}

// Namespace returns the namespace name.
func (m *MachineScope) Namespace() string {
	return m.DOMachine.Namespace
}

// IsControlPlane returns true if the machine is a control plane.
func (m *MachineScope) IsControlPlane() bool {
	return util.IsControlPlaneMachine(m.Machine)
}

// Role returns the machine role from the labels.
func (m *MachineScope) Role() string {
	if util.IsControlPlaneMachine(m.Machine) {
		return infrav1.APIServerRoleTagValue
	}
	return infrav1.NodeRoleTagValue
}

// GetProviderID returns the DOMachine providerID from the spec.
func (m *MachineScope) GetProviderID() string {
	if m.DOMachine.Spec.ProviderID != nil {
		return *m.DOMachine.Spec.ProviderID
	}
	return ""
}

// SetProviderID sets the DOMachine providerID in spec from droplet id.
func (m *MachineScope) SetProviderID(dropletID string) {
	pid := fmt.Sprintf("digitalocean://%s", dropletID)
	m.DOMachine.Spec.ProviderID = ptr.To[string](pid)
}

// SetVolumes sets the DOMachine volume IDs from droplet in status.
func (m *MachineScope) SetVolumes(volumeIDs []string) {
	volumes := make([]infrav1.DOVolume, 0, len(volumeIDs))
	for _, vID := range volumeIDs {
		volumes = append(volumes, infrav1.DOVolume{ID: vID})
	}
	m.DOMachine.Status.Volumes = volumes
}

// GetInstanceID returns the DOMachine droplet instance id by parsing Spec.ProviderID.
func (m *MachineScope) GetInstanceID() string {
	id := m.GetProviderID()

	if id == "" ||
		!regexp.MustCompile("^[^:]+://.*[^/]$").MatchString(id) {
		return ""
	}

	colonIndex := strings.Index(id, ":")
	cloudProvider := id[0:colonIndex]

	lastSlashIndex := strings.LastIndex(id, "/")
	instance := id[lastSlashIndex+1:]

	if cloudProvider == "" || instance == "" {
		return ""
	}

	return instance
}

// GetInstanceStatus returns the DOMachine droplet instance status from the status.
func (m *MachineScope) GetInstanceStatus() *infrav1.DOResourceStatus {
	return m.DOMachine.Status.InstanceStatus
}

// SetInstanceStatus sets the DOMachine droplet id.
func (m *MachineScope) SetInstanceStatus(v infrav1.DOResourceStatus) {
	m.DOMachine.Status.InstanceStatus = &v
}

// IsReady returns the DOMachine Ready Status.
func (m *MachineScope) IsReady() bool {
	return ptr.Deref(m.DOMachine.Status.Initialization.Provisioned, false)
}

// SetReady sets the DOMachine Ready Status.
func (m *MachineScope) SetReady() {
	m.DOMachine.Status.Initialization.Provisioned = ptr.To(true)
}

// HasFailed reports whether the DOMachine is in a terminal error state.
func (m *MachineScope) HasFailed() bool {
	deprecated := m.DOMachine.Status.Deprecated
	if deprecated == nil || deprecated.V1Beta1 == nil {
		return false
	}
	return deprecated.V1Beta1.FailureReason != nil || deprecated.V1Beta1.FailureMessage != nil //nolint:staticcheck // Kept until v1beta1 is removed.
}

// deprecatedV1Beta1Status returns the status that holds the failure fields, creating it if needed.
func (m *MachineScope) deprecatedV1Beta1Status() *infrav1.DOMachineV1Beta1DeprecatedStatus {
	if m.DOMachine.Status.Deprecated == nil {
		m.DOMachine.Status.Deprecated = &infrav1.DOMachineDeprecatedStatus{}
	}
	if m.DOMachine.Status.Deprecated.V1Beta1 == nil {
		m.DOMachine.Status.Deprecated.V1Beta1 = &infrav1.DOMachineV1Beta1DeprecatedStatus{}
	}
	return m.DOMachine.Status.Deprecated.V1Beta1
}

// SetFailureMessage sets the DOMachine status error message.
func (m *MachineScope) SetFailureMessage(v error) {
	m.deprecatedV1Beta1Status().FailureMessage = ptr.To[string](v.Error()) //nolint:staticcheck // Kept until v1beta1 is removed.
}

// SetFailureReason sets the DOMachine status error reason.
func (m *MachineScope) SetFailureReason(v capierrors.MachineStatusError) {
	m.deprecatedV1Beta1Status().FailureReason = &v //nolint:staticcheck // Kept until v1beta1 is removed.
}

// SetAddresses sets the address status.
func (m *MachineScope) SetAddresses(addrs []clusterv1beta2.MachineAddress) {
	m.DOMachine.Status.Addresses = addrs
}

// AdditionalTags returns AdditionalTags from the scope's DOMachine. The returned value will never be nil.
func (m *MachineScope) AdditionalTags() infrav1.Tags {
	if m.DOMachine.Spec.AdditionalTags == nil {
		m.DOMachine.Spec.AdditionalTags = infrav1.Tags{}
	}

	return m.DOMachine.Spec.AdditionalTags.DeepCopy()
}

// GetBootstrapData returns the bootstrap data from the secret in the Machine's bootstrap.dataSecretName.
func (m *MachineScope) GetBootstrapData() (string, error) {
	if m.Machine.Spec.Bootstrap.DataSecretName == nil {
		return "", errors.New("error retrieving bootstrap data: linked Machine's bootstrap.dataSecretName is nil")
	}

	secret := &corev1.Secret{}
	key := types.NamespacedName{Namespace: m.Namespace(), Name: *m.Machine.Spec.Bootstrap.DataSecretName}
	if err := m.client.Get(context.TODO(), key, secret); err != nil {
		return "", errors.Wrapf(err, "failed to retrieve bootstrap data secret for DOMachine %s/%s", m.Namespace(), m.Name())
	}

	value, ok := secret.Data["value"]
	if !ok {
		return "", errors.New("error retrieving bootstrap data: secret value key is missing")
	}
	return string(value), nil
}
