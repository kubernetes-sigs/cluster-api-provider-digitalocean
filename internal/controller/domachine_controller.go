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

// Package controller implements controller types.
package controller

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/pkg/errors"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/services/computes"
	"sigs.k8s.io/cluster-api-provider-digitalocean/util/reconciler"
	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors" //nolint:staticcheck
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/predicates"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// DOMachineReconciler reconciles a DOMachine object.
type DOMachineReconciler struct {
	client.Client
	Recorder           record.EventRecorder
	ReconcileTimeout   time.Duration
	EnableAntiAffinity bool
	// WatchFilterValue is the label value used to filter events prior to reconciliation.
	WatchFilterValue string
}

func (r *DOMachineReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	clusterToObjectFunc, err := util.ClusterToTypedObjectsMapper(r.Client, &infrav1.DOMachineList{}, mgr.GetScheme())
	if err != nil {
		return errors.Wrapf(err, "failed to create mapper for Cluster to DOMachines")
	}

	return ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrav1.DOMachine{}).
		// Don't queue a reconcile if the resource is paused or doesn't match the watch filter.
		WithEventFilter(predicates.ResourceNotPausedAndHasFilterLabel(mgr.GetScheme(), ctrl.LoggerFrom(ctx), r.WatchFilterValue)).
		Watches(
			&clusterv1beta2.Machine{},
			handler.EnqueueRequestsFromMapFunc(util.MachineToInfrastructureMapFunc(infrav1.GroupVersion.WithKind("DOMachine"))),
		).
		Watches(
			&infrav1.DOCluster{},
			handler.EnqueueRequestsFromMapFunc(r.DOClusterToDOMachines(ctx)),
		).
		Watches(
			&clusterv1beta2.Cluster{},
			handler.EnqueueRequestsFromMapFunc(clusterToObjectFunc),
			builder.WithPredicates(predicates.ClusterPausedTransitionsOrInfrastructureProvisioned(mgr.GetScheme(), ctrl.LoggerFrom(ctx))),
		).
		Complete(r)
}

// DOClusterToDOMachines convert the cluster to machines spec.
func (r *DOMachineReconciler) DOClusterToDOMachines(ctx context.Context) handler.MapFunc {
	log := ctrl.LoggerFrom(ctx)
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		result := []ctrl.Request{}

		c, ok := o.(*infrav1.DOCluster)
		if !ok {
			log.Error(errors.Errorf("expected a DOCluster but got a %T", o), "failed to get DOMachine for DOCluster")
			return nil
		}

		cluster, err := util.GetOwnerCluster(ctx, r.Client, c.ObjectMeta)
		switch {
		case apierrors.IsNotFound(err) || cluster == nil:
			return result
		case err != nil:
			log.Error(err, "failed to get owning cluster")
			return result
		}

		labels := map[string]string{clusterv1beta2.ClusterNameLabel: cluster.Name}
		machineList := &clusterv1beta2.MachineList{}
		if err := r.List(ctx, machineList, client.InNamespace(c.Namespace), client.MatchingLabels(labels)); err != nil {
			log.Error(err, "failed to list Machines")
			return nil
		}
		for _, m := range machineList.Items {
			if m.Spec.InfrastructureRef.Name == "" {
				continue
			}
			name := client.ObjectKey{Namespace: m.Namespace, Name: m.Spec.InfrastructureRef.Name}
			result = append(result, ctrl.Request{NamespacedName: name})
		}

		return result
	}
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=domachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=domachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machines;machines/status,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups="",resources=secrets;,verbs=get;list;watch

func (r *DOMachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	ctx, cancel := context.WithTimeout(ctx, reconciler.DefaultedLoopTimeout(r.ReconcileTimeout))
	defer cancel()

	log := ctrl.LoggerFrom(ctx)

	doMachine := &infrav1.DOMachine{}
	if err := r.Get(ctx, req.NamespacedName, doMachine); err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	// Fetch the Machine.
	machine, err := util.GetOwnerMachine(ctx, r.Client, doMachine.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if machine == nil {
		log.Info("Machine Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	// Fetch the Cluster.
	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, machine.ObjectMeta)
	if err != nil {
		log.Info("Machine is missing cluster label or cluster does not exist")
		return reconcile.Result{}, nil
	}

	doCluster := &infrav1.DOCluster{}
	doClusterNamespacedName := client.ObjectKey{
		Namespace: doMachine.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}
	if err := r.Get(ctx, doClusterNamespacedName, doCluster); err != nil {
		log.Info("DOluster is not available yet")
		return reconcile.Result{}, nil
	}

	// Return early if the object or Cluster is paused.
	if annotations.IsPaused(cluster, doMachine) {
		log.Info("DOMachine or linked Cluster is marked as paused. Won't reconcile")
		return ctrl.Result{}, nil
	}

	// Create the cluster scope
	clusterScope, err := scope.NewClusterScope(scope.ClusterScopeParams{
		Client:    r.Client,
		Logger:    log,
		Cluster:   cluster,
		DOCluster: doCluster,
	})
	if err != nil {
		return reconcile.Result{}, err
	}

	// Create the machine scope
	machineScope, err := scope.NewMachineScope(scope.MachineScopeParams{
		Logger:             log,
		Client:             r.Client,
		Cluster:            cluster,
		Machine:            machine,
		DOCluster:          doCluster,
		DOMachine:          doMachine,
		EnableAntiAffinity: r.EnableAntiAffinity,
	})
	if err != nil {
		return reconcile.Result{}, errors.Errorf("failed to create scope: %+v", err)
	}

	// Always close the scope when exiting this function so we can persist any DOMachine changes.
	defer func() {
		if err := machineScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
	}()

	// Handle deleted machines
	if !doMachine.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, machineScope, clusterScope)
	}

	return r.reconcile(ctx, machineScope, clusterScope)
}

func (r *DOMachineReconciler) reconcileVolumes(ctx context.Context, mscope *scope.MachineScope, cscope *scope.ClusterScope) (reconcile.Result, error) { //nolint: unparam
	mscope.Info("Reconciling DOMachine Volumes")
	computesvc := computes.NewService(ctx, cscope)
	domachine := mscope.DOMachine
	for _, disk := range domachine.Spec.DataDisks {
		volName := infrav1.DataDiskName(domachine, disk.NameSuffix)
		vol, err := computesvc.GetVolumeByName(volName)
		if err != nil {
			return reconcile.Result{}, err
		}
		if vol == nil {
			_, err = computesvc.CreateVolume(disk, volName)
			if err != nil {
				return reconcile.Result{}, err
			}
		}
		// TODO(gottwald): reconcile disk resizes here (at least grow)
	}
	return reconcile.Result{}, nil
}

func (r *DOMachineReconciler) reconcile(ctx context.Context, machineScope *scope.MachineScope, clusterScope *scope.ClusterScope) (reconcile.Result, error) {
	machineScope.Info("Reconciling DOMachine")
	domachine := machineScope.DOMachine
	// If the DOMachine is in an error state, return early.
	if machineScope.HasFailed() {
		machineScope.Info("Error state detected, skipping reconciliation")
		return reconcile.Result{}, nil
	}

	// If the DOMachine doesn't have our finalizer, add it.
	controllerutil.AddFinalizer(domachine, infrav1.MachineFinalizer)

	if !ptr.Deref(machineScope.Cluster.Status.Initialization.InfrastructureProvisioned, false) {
		machineScope.Info("Cluster infrastructure is not provisioned yet")
		return reconcile.Result{}, nil
	}

	// Make sure bootstrap data is available and populated.
	if machineScope.Machine.Spec.Bootstrap.DataSecretName == nil {
		machineScope.Info("Bootstrap data secret reference is not yet available")
		return reconcile.Result{}, nil
	}

	// Make sure the droplet volumes are reconciled
	if result, err := r.reconcileVolumes(ctx, machineScope, clusterScope); err != nil {
		return result, fmt.Errorf("failed to reconcile volumes: %w", err)
	}

	// Once a droplet is marked active, it should never switch to a different
	// state again (other than archived, which is handled by the delete
	// reconciler). Return early in this case to skip doing unnecessary API
	// requests.
	if machineScope.IsReady() {
		return reconcile.Result{}, nil
	}

	computesvc := computes.NewService(ctx, clusterScope)
	droplet, err := computesvc.GetDroplet(machineScope.GetInstanceID())
	if err != nil {
		return reconcile.Result{}, err
	}
	if droplet == nil {
		droplet, err = computesvc.CreateDroplet(machineScope)
		if err != nil {
			err = errors.Errorf("Failed to create droplet instance for DOMachine %s/%s: %v", domachine.Namespace, domachine.Name, err)
			r.Recorder.Event(domachine, corev1.EventTypeWarning, "InstanceCreatingError", err.Error())
			machineScope.SetInstanceStatus(infrav1.DOResourceStatusErrored)
			return reconcile.Result{}, err
		}
		r.Recorder.Eventf(domachine, corev1.EventTypeNormal, "InstanceCreated", "Created new droplet instance - %s", droplet.Name)
	}

	machineScope.SetProviderID(strconv.Itoa(droplet.ID))
	machineScope.SetVolumes(droplet.VolumeIDs)
	machineScope.SetInstanceStatus(infrav1.DOResourceStatus(droplet.Status))

	publicNetworking := ptr.Deref(domachine.Spec.PublicNetworking, true)
	addrs, err := computesvc.GetDropletAddress(droplet, publicNetworking)
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "failed to get droplet addresses")
	}
	machineScope.SetAddresses(addrs)

	// Proceed to reconcile the DOMachine state.
	switch infrav1.DOResourceStatus(droplet.Status) {
	case infrav1.DOResourceStatusNew:
		machineScope.Info("Machine instance is pending", "instance-id", machineScope.GetInstanceID())
		return reconcile.Result{RequeueAfter: 10 * time.Second}, nil
	case infrav1.DOResourceStatusRunning:
		machineScope.Info("Machine instance is active", "instance-id", machineScope.GetInstanceID())
		// A ready DOMachine is not reconciled again, so wait until it has all its addresses.
		wantAddrs := 1
		if publicNetworking {
			wantAddrs = 2
		}
		if len(addrs) < wantAddrs {
			machineScope.Info("Waiting for the droplet's IP addresses", "instance-id", machineScope.GetInstanceID())
			return reconcile.Result{RequeueAfter: 10 * time.Second}, nil
		}
		machineScope.SetReady()
		r.Recorder.Eventf(domachine, corev1.EventTypeNormal, "DOMachineReady", "DOMachine %s - has ready status", droplet.Name)
		return reconcile.Result{}, nil
	default:
		machineScope.SetFailureReason(capierrors.UpdateMachineError)
		machineScope.SetFailureMessage(errors.Errorf("Instance status %q is unexpected", droplet.Status))
		return reconcile.Result{}, nil
	}
}
func (r *DOMachineReconciler) reconcileDeleteVolumes(ctx context.Context, mscope *scope.MachineScope, cscope *scope.ClusterScope) (reconcile.Result, error) { //nolint: unparam
	mscope.Info("Reconciling delete DOMachine Volumes")
	computesvc := computes.NewService(ctx, cscope)
	domachine := mscope.DOMachine
	for _, disk := range domachine.Spec.DataDisks {
		volName := infrav1.DataDiskName(domachine, disk.NameSuffix)
		vol, err := computesvc.GetVolumeByName(volName)
		if err != nil {
			return reconcile.Result{}, err
		}
		if vol == nil {
			continue
		}
		if err = computesvc.DeleteVolume(vol.ID); err != nil {
			return reconcile.Result{}, err
		}
		r.Recorder.Eventf(domachine, corev1.EventTypeNormal, "VolumeDeleted", "Deleted the storage volume - %s", vol.Name)
	}
	return reconcile.Result{}, nil
}

func (r *DOMachineReconciler) reconcileDelete(ctx context.Context, machineScope *scope.MachineScope, clusterScope *scope.ClusterScope) (reconcile.Result, error) {
	machineScope.Info("Reconciling delete DOMachine")
	domachine := machineScope.DOMachine

	computesvc := computes.NewService(ctx, clusterScope)
	droplet, err := computesvc.GetDroplet(machineScope.GetInstanceID())
	if err != nil {
		return reconcile.Result{}, err
	}

	if droplet != nil {
		if err := computesvc.DeleteDroplet(machineScope.GetInstanceID()); err != nil {
			return reconcile.Result{}, err
		}
	} else {
		clusterScope.V(2).Info("Unable to locate droplet instance")
		r.Recorder.Eventf(domachine, corev1.EventTypeWarning, "NoInstanceFound", "Skip deleting")
	}
	if result, err := r.reconcileDeleteVolumes(ctx, machineScope, clusterScope); err != nil {
		return result, fmt.Errorf("failed to reconcile delete volumes: %w", err)
	}
	r.Recorder.Eventf(domachine, corev1.EventTypeNormal, "InstanceDeleted", "Deleted a instance - %s", machineScope.Name())
	controllerutil.RemoveFinalizer(domachine, infrav1.MachineFinalizer)
	return reconcile.Result{}, nil
}
