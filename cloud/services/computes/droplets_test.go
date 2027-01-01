/*
Copyright 2023 The Kubernetes Authors.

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

package computes

import (
	"context"
	"net/http"
	"os"
	"reflect"
	"testing"

	"github.com/digitalocean/godo"
	"github.com/pkg/errors"
	"go.uber.org/mock/gomock"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	infrav1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/services/computes/mock_computes"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/services/computesenhanced"
	"sigs.k8s.io/cluster-api-provider-digitalocean/cloud/services/computesenhanced/mock_computesenhanced"
)

var (
	scheme = runtime.NewScheme()
)

type CreateDropletRequestArgs struct {
	SSHKeys           []godo.DropletCreateSSHKey
	PrivateNetworking bool
	PublicNetworking  *bool
	Volumes           []godo.DropletCreateVolume
}

type CreateDropletArgs struct {
	cluster            *clusterv1beta2.Cluster
	docluster          *infrav1.DOCluster
	machine            *clusterv1beta2.Machine
	domachine          *infrav1.DOMachine
	enableAntiAffinity bool
}

type CreateDropletCustomization struct {
	customMachineSpec   *clusterv1beta2.MachineSpec
	customDOMachineSpec *infrav1.DOMachineSpec
	customMachineLabels map[string]string
	enableAntiAffinity  bool
}

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(infrav1.AddToScheme(scheme))
	utilruntime.Must(clusterv1beta2.AddToScheme(scheme))
}

func newCreateDropletArgs(customization *CreateDropletCustomization) *CreateDropletArgs {
	args := &CreateDropletArgs{
		cluster: &clusterv1beta2.Cluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "capdo-test",
				Namespace: "default",
			},
		},
		docluster: &infrav1.DOCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "capdo-test",
				Namespace: "default",
			},
			Spec: infrav1.DOClusterSpec{
				Region: "nyc1",
			},
		},
		machine: &clusterv1beta2.Machine{
			ObjectMeta: metav1.ObjectMeta{
				Name: "capdo-test-control-plane-h8f6l",
				Labels: map[string]string{
					"cluster.x-k8s.io/control-plane": "",
				},
			},
			Spec: clusterv1beta2.MachineSpec{
				Bootstrap: clusterv1beta2.Bootstrap{
					DataSecretName: ptr.To("bootstrap-data"),
				},
			},
		},
		domachine: &infrav1.DOMachine{
			ObjectMeta: metav1.ObjectMeta{
				Name: "capdo-test-control-plane-nkkxn",
			},
			Spec: infrav1.DOMachineSpec{
				Image: intstr.FromInt(63624555),
				Size:  "s-2vcpu-2gb",
			},
		},
	}
	if customization != nil {
		args.enableAntiAffinity = customization.enableAntiAffinity

		if customization.customMachineLabels != nil {
			args.machine.Labels = customization.customMachineLabels
		}
		if customization.customMachineSpec != nil {
			args.machine.Spec = *customization.customMachineSpec
		}
		if customization.customDOMachineSpec != nil {
			args.domachine.Spec = *customization.customDOMachineSpec
		}
	}

	return args
}

func newCreateDropletRequest(args *CreateDropletRequestArgs) *godo.DropletCreateRequest {
	r := &godo.DropletCreateRequest{
		Name:    "capdo-test-control-plane-nkkxn",
		Region:  "nyc1",
		Size:    "s-2vcpu-2gb",
		SSHKeys: []godo.DropletCreateSSHKey{},
		Image: godo.DropletCreateImage{
			ID: 63624555,
		},

		UserData:          "data",
		Backups:           false,
		IPv6:              false,
		PrivateNetworking: args.PrivateNetworking,
		Monitoring:        false,
		Volumes:           []godo.DropletCreateVolume{},
		VPCUUID:           "",
		Tags: infrav1.BuildTags(infrav1.BuildTagParams{
			ClusterName: "capdo-test",
			Name:        "capdo-test-control-plane-nkkxn",
			Role:        infrav1.APIServerRoleTagValue,
		}),
	}
	if args.SSHKeys != nil {
		r.SSHKeys = args.SSHKeys
	}
	if args.Volumes != nil {
		r.Volumes = args.Volumes
	}
	if args.PublicNetworking != nil {
		r.PublicNetworking = args.PublicNetworking
	}
	return r
}

func TestService_GetDroplet(t *testing.T) {
	os.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "super-secret-token")
	defer os.Unsetenv("DIGITALOCEAN_ACCESS_TOKEN") //nolint:errcheck

	mctrl := gomock.NewController(t)
	defer mctrl.Finish()

	type args struct {
		id string
	}
	tests := []struct {
		name    string
		args    args
		expect  func(md *mock_computesenhanced.MockDropletsServiceMockRecorder)
		want    *godo.Droplet
		wantErr bool
	}{
		{
			name: "default",
			args: args{
				id: "123456",
			},
			expect: func(md *mock_computesenhanced.MockDropletsServiceMockRecorder) {
				md.Get(gomock.Any(), 123456).
					Return(
						&godo.Droplet{
							ID:   123456,
							Name: "test-droplet",
						},
						&godo.Response{},
						nil,
					)
			},
			want: &godo.Droplet{
				ID:   123456,
				Name: "test-droplet",
			},
		},
		{
			name: "id is empty string (should not return an error)",
			args: args{
				id: "",
			},
			expect:  func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder) {},
			wantErr: false,
		},
		{
			name: "id is not numeric (should return an error)",
			args: args{
				id: "aaa",
			},
			expect:  func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder) {},
			wantErr: true,
		},
		{
			name: "droplet not found (should not return an error)",
			args: args{
				id: "123456",
			},
			expect: func(md *mock_computesenhanced.MockDropletsServiceMockRecorder) {
				md.Get(gomock.Any(), 123456).
					Return(
						&godo.Droplet{},
						&godo.Response{
							Response: &http.Response{
								StatusCode: http.StatusNotFound,
							},
						},
						errors.New("droplet not found"),
					)
			},
			wantErr: false,
		},
		{
			name: "godo return unknown error",
			args: args{
				id: "123456",
			},
			expect: func(md *mock_computesenhanced.MockDropletsServiceMockRecorder) {
				md.Get(gomock.Any(), 123456).
					Return(
						&godo.Droplet{},
						&godo.Response{
							Response: &http.Response{
								StatusCode: http.StatusInternalServerError,
							},
						},
						errors.New("unexpected error"),
					)
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.TODO()
			mdroplet := mock_computesenhanced.NewMockDropletsService(mctrl)
			cscope, err := scope.NewClusterScope(scope.ClusterScopeParams{
				Client:    fake.NewClientBuilder().WithScheme(scheme).Build(),
				Cluster:   &clusterv1beta2.Cluster{},
				DOCluster: &infrav1.DOCluster{},
				DOClients: scope.DOClients{
					Droplets: mdroplet,
				},
			})
			if err != nil {
				t.Fatalf("did not expect err: %v", err)
			}

			tt.expect(mdroplet.EXPECT())
			s := NewService(ctx, cscope)
			got, err := s.GetDroplet(tt.args.id)
			if (err != nil) != tt.wantErr {
				t.Errorf("Service.GetDroplet() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Service.GetDroplet() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestService_CreateDroplet(t *testing.T) {
	os.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "super-secret-token")
	defer os.Unsetenv("DIGITALOCEAN_ACCESS_TOKEN") //nolint:errcheck

	mctrl := gomock.NewController(t)
	defer mctrl.Finish()

	tests := []struct {
		name    string
		args    *CreateDropletArgs
		expect  func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, mk *mock_computes.MockKeysServiceMockRecorder, mi *mock_computes.MockImagesServiceMockRecorder, ms *mock_computes.MockStorageServiceMockRecorder)
		want    *godo.Droplet
		wantErr bool
	}{
		{
			name: "default",
			args: newCreateDropletArgs(nil),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "private droplet",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image:            intstr.FromInt(63624555),
					Size:             "s-2vcpu-2gb",
					PublicNetworking: ptr.To(false),
				},
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
					PublicNetworking:  ptr.To(false),
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "failed creating droplet (should return an error)",
			args: newCreateDropletArgs(nil),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "").Return(nil, errors.New("failed to create droplet"))
			},
			wantErr: true,
		},
		{
			name: "failed getting bootstrap data (should return an error)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineSpec: &clusterv1beta2.MachineSpec{
					Bootstrap: clusterv1beta2.Bootstrap{
						DataSecretName: ptr.To("no-exist-bootstrap-data"),
					}},
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
			},
			wantErr: true,
		},
		{
			name: "with provided ssh key fingerprint",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Size:  "s-2vcpu-2gb",
					Image: intstr.FromInt(63624555),
					SSHKeys: []intstr.IntOrString{
						intstr.FromString("12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53"),
					},
				},
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, mk *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				mk.GetByFingerprint(gomock.Any(), "12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53").Return(&godo.Key{ID: 12345, Fingerprint: "12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53"}, nil, nil)
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
					SSHKeys: []godo.DropletCreateSSHKey{
						{
							ID:          12345,
							Fingerprint: "12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53",
						},
					},
				}
				r := newCreateDropletRequest(args)
				mdis.CreateWithAffinity(gomock.Any(), r, "").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "with image slug (should getting image id by slug)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromString("capi-image"),
					Size:  "s-2vcpu-2gb",
				},
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, mi *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				mi.GetBySlug(gomock.Any(), "capi-image").Return(&godo.Image{ID: 63624555}, nil, nil)
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "failed getting image (should return an error)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromString("capi-image"),
					Size:  "s-2vcpu-2gb",
				},
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, mi *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				mi.GetBySlug(gomock.Any(), "capi-image").Return(nil, nil, errors.New("error getting image"))
			},
			wantErr: true,
		},
		{
			name: "with provided ssh key fingerprint but failed getting keys (should return an error)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromInt(63624555),
					SSHKeys: []intstr.IntOrString{
						intstr.FromString("12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53"),
					},
				},
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, mk *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				mk.GetByFingerprint(gomock.Any(), "12:f8:7e:78:61:b4:bf:e2:de:24:15:96:4e:d4:72:53").Return(&godo.Key{}, nil, errors.New("error getting keys"))
			},
			wantErr: true,
		},
		{
			name: "with provided data disk",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromInt(63624555),
					Size:  "s-2vcpu-2gb",
					DataDisks: []infrav1.DataDisk{
						{
							NameSuffix:      "etcd",
							FilesystemType:  "ext4",
							FilesystemLabel: "etcd_data",
							DiskSizeGB:      256,
						},
					},
				},
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, ms *mock_computes.MockStorageServiceMockRecorder) {
				ms.ListVolumes(gomock.Any(), &godo.ListVolumeParams{Name: "capdo-test-control-plane-nkkxn-etcd", Region: "nyc1"}).Return([]godo.Volume{{ID: "1234"}}, nil, nil)
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
					Volumes: []godo.DropletCreateVolume{
						{
							ID: "1234",
						},
					},
				}
				r := newCreateDropletRequest(args)
				mdis.CreateWithAffinity(gomock.Any(), r, "").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "with provided data disk but volume doesn't exists (should return an error)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromInt(63624555),
					Size:  "s-2vcpu-2gb",
					DataDisks: []infrav1.DataDisk{
						{
							NameSuffix:      "etcd",
							FilesystemType:  "ext4",
							FilesystemLabel: "etcd_data",
							DiskSizeGB:      256,
						},
					},
				},
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, ms *mock_computes.MockStorageServiceMockRecorder) {
				ms.ListVolumes(gomock.Any(), &godo.ListVolumeParams{Name: "capdo-test-control-plane-nkkxn-etcd", Region: "nyc1"}).Return([]godo.Volume{}, nil, nil)
			},
			wantErr: true,
		},
		{
			name: "with provided data disk but failed getting volume (should return an error)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customDOMachineSpec: &infrav1.DOMachineSpec{
					Image: intstr.FromInt(63624555),
					Size:  "s-2vcpu-2gb",
					DataDisks: []infrav1.DataDisk{
						{
							NameSuffix:      "etcd",
							FilesystemType:  "ext4",
							FilesystemLabel: "etcd_data",
							DiskSizeGB:      256,
						},
					},
				},
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, ms *mock_computes.MockStorageServiceMockRecorder) {
				ms.ListVolumes(gomock.Any(), &godo.ListVolumeParams{Name: "capdo-test-control-plane-nkkxn-etcd", Region: "nyc1"}).Return([]godo.Volume{}, nil, errors.New("error getting volume"))
			},
			wantErr: true,
		},
		{
			name: "with HV affinity enabled (control plane node)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineLabels: map[string]string{
					"cluster.x-k8s.io/control-plane":      "true",
					"cluster.x-k8s.io/cluster-name":       "capdo-test",
					"cluster.x-k8s.io/control-plane-name": "md-0",
				},
				enableAntiAffinity: true,
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "capdo-test-md-0").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "with HV affinity enabled - missing cluster name affinity label (control plane node)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineLabels: map[string]string{
					"cluster.x-k8s.io/control-plane":      "true",
					"cluster.x-k8s.io/control-plane-name": "md-0",
				},
				enableAntiAffinity: true,
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
			},
			wantErr: true,
		},
		{
			name: "with HV affinity enabled (worker node)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineLabels: map[string]string{
					"cluster.x-k8s.io/control-plane":   "",
					"cluster.x-k8s.io/cluster-name":    "capdo-test",
					"cluster.x-k8s.io/deployment-name": "md-0",
				},
				enableAntiAffinity: true,
			}),
			expect: func(mdis *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
				args := &CreateDropletRequestArgs{
					PrivateNetworking: true,
				}
				mdis.CreateWithAffinity(gomock.Any(), newCreateDropletRequest(args), "capdo-test-md-0").Return(&computesenhanced.DropletCreateWithAntiAffinityResponse{
					Droplet: &godo.Droplet{ID: 123456},
				}, nil)
			},
			want: &godo.Droplet{ID: 123456},
		},
		{
			name: "with HV affinity enabled - missing cluster name affinity label (worker node)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineLabels: map[string]string{
					"cluster.x-k8s.io/control-plane":   "",
					"cluster.x-k8s.io/deployment-name": "capdo-test",
				},
				enableAntiAffinity: true,
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
			},
			wantErr: true,
		},
		{
			name: "with HV affinity enabled - missing deployment name affinity label (worker node)",
			args: newCreateDropletArgs(&CreateDropletCustomization{
				customMachineLabels: map[string]string{
					"cluster.x-k8s.io/control-plane": "",
					"cluster.x-k8s.io/cluster-name":  "capdo-test",
				},
				enableAntiAffinity: true,
			}),
			expect: func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder, _ *mock_computes.MockKeysServiceMockRecorder, _ *mock_computes.MockImagesServiceMockRecorder, _ *mock_computes.MockStorageServiceMockRecorder) {
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.TODO()
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name: "bootstrap-data",
				},
				Data: map[string][]byte{
					"value": []byte("data"),
				},
			}

			fclient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
			mscope, err := scope.NewMachineScope(scope.MachineScopeParams{
				Client:             fclient,
				Cluster:            tt.args.cluster,
				DOCluster:          tt.args.docluster,
				Machine:            tt.args.machine,
				DOMachine:          tt.args.domachine,
				EnableAntiAffinity: tt.args.enableAntiAffinity,
			})
			if err != nil {
				t.Fatalf("did not expect err: %v", err)
			}

			mks := mock_computes.NewMockKeysService(mctrl)
			mis := mock_computes.NewMockImagesService(mctrl)
			mss := mock_computes.NewMockStorageService(mctrl)
			mdis := mock_computesenhanced.NewMockDropletsService(mctrl)
			cscope, err := scope.NewClusterScope(scope.ClusterScopeParams{
				Client:    fclient,
				Cluster:   tt.args.cluster,
				DOCluster: tt.args.docluster,
				DOClients: scope.DOClients{
					Keys:     mks,
					Images:   mis,
					Storage:  mss,
					Droplets: mdis,
				},
			})
			if err != nil {
				t.Fatalf("did not expect err: %v", err)
			}

			tt.expect(mdis.EXPECT(), mks.EXPECT(), mis.EXPECT(), mss.EXPECT())
			s := NewService(ctx, cscope)
			got, err := s.CreateDroplet(mscope)
			if (err != nil) != tt.wantErr {
				t.Errorf("Service.CreateDroplet() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Service.CreateDroplet() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestService_DeleteDroplet(t *testing.T) {
	os.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "super-secret-token")
	defer os.Unsetenv("DIGITALOCEAN_ACCESS_TOKEN") //nolint:errcheck

	mctrl := gomock.NewController(t)
	defer mctrl.Finish()

	type args struct {
		id string
	}
	tests := []struct {
		name                string
		args                args
		expect              func(md *mock_computesenhanced.MockDropletsServiceMockRecorder)
		expectDeleteDroplet *gomock.Call
		wantErr             bool
	}{
		{
			name: "default",
			args: args{
				"12345",
			},
			expect: func(md *mock_computesenhanced.MockDropletsServiceMockRecorder) {
				md.Delete(gomock.Any(), 12345).Return(nil, nil)
			},
		},
		{
			name: "id is empty string (should return an error)",
			args: args{
				"",
			},
			expect:  func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder) {},
			wantErr: true,
		},
		{
			name: "id is not numeric (should return an error)",
			args: args{
				id: "aaa",
			},
			wantErr: true,
			expect:  func(_ *mock_computesenhanced.MockDropletsServiceMockRecorder) {},
		},
		{
			name: "failed deleting droplet (should return an error)",
			args: args{
				"12345",
			},
			expect: func(md *mock_computesenhanced.MockDropletsServiceMockRecorder) {
				md.Delete(gomock.Any(), 12345).Return(nil, errors.New("error deleting droplet"))
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.TODO()
			mdroplet := mock_computesenhanced.NewMockDropletsService(mctrl)
			cscope, err := scope.NewClusterScope(scope.ClusterScopeParams{
				Client:    fake.NewClientBuilder().WithScheme(scheme).Build(),
				Cluster:   &clusterv1beta2.Cluster{},
				DOCluster: &infrav1.DOCluster{},
				DOClients: scope.DOClients{
					Droplets: mdroplet,
				},
			})
			if err != nil {
				t.Fatalf("did not expect err: %v", err)
			}

			tt.expect(mdroplet.EXPECT())
			s := NewService(ctx, cscope)
			if err := s.DeleteDroplet(tt.args.id); (err != nil) != tt.wantErr {
				t.Errorf("Service.DeleteDroplet() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_GetDropletAddress(t *testing.T) {
	os.Setenv("DIGITALOCEAN_ACCESS_TOKEN", "super-secret-token")
	defer os.Unsetenv("DIGITALOCEAN_ACCESS_TOKEN") //nolint:errcheck

	type args struct {
		droplet          *godo.Droplet
		publicNetworking bool
	}
	tests := []struct {
		name    string
		args    args
		want    []clusterv1beta2.MachineAddress
		wantErr bool
	}{
		{
			name: "public droplet",
			args: args{
				droplet: &godo.Droplet{
					ID:   1234,
					Name: "capdo-test",
					Networks: &godo.Networks{
						V4: []godo.NetworkV4{
							{
								Type:      "private",
								IPAddress: "10.0.0.1",
							},
							{
								Type:      "public",
								IPAddress: "192.168.1.1",
							},
						},
					},
				},
				publicNetworking: true,
			},
			want: []clusterv1beta2.MachineAddress{
				{
					Type:    clusterv1beta2.MachineInternalIP,
					Address: "10.0.0.1",
				},
				{
					Type:    clusterv1beta2.MachineExternalIP,
					Address: "192.168.1.1",
				},
			},
		},
		{
			name: "private droplet",
			args: args{
				droplet: &godo.Droplet{
					ID:   1234,
					Name: "capdo-test",
					Networks: &godo.Networks{
						V4: []godo.NetworkV4{
							{
								Type:      "private",
								IPAddress: "10.0.0.1",
							},
						},
					},
				},
				publicNetworking: false,
			},
			want: []clusterv1beta2.MachineAddress{
				{
					Type:    clusterv1beta2.MachineInternalIP,
					Address: "10.0.0.1",
				},
			},
		},
		{
			name: "droplet without addresses yet",
			args: args{
				droplet:          &godo.Droplet{ID: 1234, Name: "capdo-test", Networks: &godo.Networks{}},
				publicNetworking: true,
			},
			want: []clusterv1beta2.MachineAddress{},
		},
		{
			name: "droplet without a public address yet",
			args: args{
				droplet: &godo.Droplet{
					ID:   1234,
					Name: "capdo-test",
					Networks: &godo.Networks{
						V4: []godo.NetworkV4{{Type: "private", IPAddress: "10.0.0.1"}},
					},
				},
				publicNetworking: true,
			},
			want: []clusterv1beta2.MachineAddress{
				{
					Type:    clusterv1beta2.MachineInternalIP,
					Address: "10.0.0.1",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.TODO()
			cscope, err := scope.NewClusterScope(scope.ClusterScopeParams{
				Client:    fake.NewClientBuilder().WithScheme(scheme).Build(),
				Cluster:   &clusterv1beta2.Cluster{},
				DOCluster: &infrav1.DOCluster{},
			})
			if err != nil {
				t.Fatalf("did not expect err: %v", err)
			}

			s := NewService(ctx, cscope)
			got, err := s.GetDropletAddress(tt.args.droplet, tt.args.publicNetworking)
			if (err != nil) != tt.wantErr {
				t.Errorf("Service.GetDropletAddress() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Service.GetDropletAddress() = %v, want %v", got, tt.want)
			}
		})
	}
}
