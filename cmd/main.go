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

// Package main
package main

import (
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "net/http/pprof"

	// +kubebuilder:scaffold:imports

	"github.com/spf13/pflag"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	cgrecord "k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	clusterv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/flags"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/certwatcher"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	infrav1alpha4 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1alpha4"
	infrav1beta1 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta1"
	infrav1beta2 "sigs.k8s.io/cluster-api-provider-digitalocean/api/v1beta2"
	infrawebhooks "sigs.k8s.io/cluster-api-provider-digitalocean/api/webhooks"
	capdocontroller "sigs.k8s.io/cluster-api-provider-digitalocean/internal/controller"
	dnsutil "sigs.k8s.io/cluster-api-provider-digitalocean/util/dns"
	dnsresolver "sigs.k8s.io/cluster-api-provider-digitalocean/util/dns/resolver"
	"sigs.k8s.io/cluster-api-provider-digitalocean/util/reconciler"
	"sigs.k8s.io/cluster-api-provider-digitalocean/version"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	klog.InitFlags(nil)

	_ = clientgoscheme.AddToScheme(scheme)
	_ = infrav1alpha4.AddToScheme(scheme)
	_ = infrav1beta1.AddToScheme(scheme)
	_ = infrav1beta2.AddToScheme(scheme)
	_ = clusterv1beta2.AddToScheme(scheme)
	// +kubebuilder:scaffold:scheme
}

var (
	leaderElectionLeaseDuration    time.Duration
	leaderElectionRenewDeadline    time.Duration
	leaderElectionRetryPeriod      time.Duration
	syncPeriod                     time.Duration
	reconcileTimeout               time.Duration
	leaderElectionNamespace        string
	healthAddr                     string
	watchNamespace                 string
	profilerAddress                string
	webhookPort                    int
	enableLeaderElection           bool
	enableAntiAffinity             bool
	restConfigQPS                  float32
	restConfigBurst                int
	metricsAddr                    string
	probeAddr                      string
	webhookCertPath                string
	metricsCertPath                string
	metricsCertName                string
	metricsCertKey                 string
	secureMetrics                  bool
	webhookCertName                string
	webhookCertKey                 string
	watchFilterValue               string
	managerOptions                 = flags.ManagerOptions{}
	maxConcurrentReconcilesCluster int
	maxConcurrentReconcilesMachine int
)

func initFlags(fs *pflag.FlagSet) {
	fs.BoolVar(&enableLeaderElection, "leader-elect", false, "Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager.")
	fs.StringVar(&leaderElectionNamespace, "leader-election-namespace", "", "Namespace that the controller performs leader election in. If unspecified, the controller will discover which namespace it is running in.")
	fs.DurationVar(&leaderElectionLeaseDuration, "leader-elect-lease-duration", 15*time.Second, "Interval at which non-leader candidates will wait to force acquire leadership (duration string)")
	fs.DurationVar(&leaderElectionRenewDeadline, "leader-elect-renew-deadline", 10*time.Second, "Duration that the leading controller manager will retry refreshing leadership before giving up (duration string)")
	fs.DurationVar(&leaderElectionRetryPeriod, "leader-elect-retry-period", 2*time.Second, "Duration the LeaderElector clients should wait between tries of actions (duration string)")
	fs.BoolVar(&enableAntiAffinity, "enable-anti-affinity", false, "Set anti-affinity placement groups when creating droplets. If this is set to true droplets are configured for placement on different hypervisors.")
	fs.StringVar(&healthAddr, "health-addr", ":9440", "The address the health endpoint binds to.")
	fs.StringVar(&watchFilterValue, "watch-filter", "", fmt.Sprintf("Label value that the controller watches to reconcile cluster-api objects. Label key is always %s. If unspecified, the controller watches for all cluster-api objects.", clusterv1beta2.WatchLabel))
	fs.StringVar(&watchNamespace, "namespace", "", "Namespace that the controller watches to reconcile cluster-api objects. If unspecified, the controller watches for cluster-api objects across all namespaces.")
	fs.StringVar(&profilerAddress, "profiler-address", "", "Bind address to expose the pprof profiler (e.g. localhost:6060)")
	fs.DurationVar(&syncPeriod, "sync-period", 10*time.Minute, "The minimum interval at which watched resources are reconciled (e.g. 10m)")
	fs.IntVar(&webhookPort, "webhook-port", 9443, "The port the webhook server listens on.")
	fs.DurationVar(&reconcileTimeout, "reconcile-timeout", reconciler.DefaultLoopTimeout, "The maximum duration a reconcile loop can run (e.g. 90m)")
	fs.Float32Var(&restConfigQPS, "kube-api-qps", 100, "Maximum queries per second from the controller client to the Kubernetes API server.")
	fs.IntVar(&restConfigBurst, "kube-api-burst", 200, "Maximum number of queries that should be allowed in one burst from the controller client to the Kubernetes API server.")
	fs.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	fs.StringVar(&metricsAddr, "metrics-bind-address", ":8443", "The address the metrics endpoint binds to.")
	fs.StringVar(&webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	fs.StringVar(&metricsCertPath, "metrics-cert-path", "", "The directory that contains the metrics server certificate.")
	fs.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	fs.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	fs.BoolVar(&secureMetrics, "metrics-secure", true, "If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	fs.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	fs.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	fs.IntVar(&maxConcurrentReconcilesCluster, "max-concurrent-reconciles-cluster", 2, "Maximum concurrent reconciles for clusters")
	fs.IntVar(&maxConcurrentReconcilesMachine, "max-concurrent-reconciles-machine", 5, "Maximum concurrent reconciles for machines")

	// TLS settings for the webhook and metrics servers, and the diagnostics endpoint, as in Cluster API.
	flags.AddManagerOptions(fs, &managerOptions)

	_ = fs.MarkDeprecated("health-addr", "use --health-probe-bind-address instead")
	_ = fs.MarkDeprecated("metrics-bind-address", "use --diagnostics-address instead")
	_ = fs.MarkDeprecated("metrics-secure", "use --insecure-diagnostics instead")
}

// resolveManagerOptions returns the manager options with the deprecated metrics flags applied.
// --metrics-bind-address and --metrics-secure are only honored when they are set explicitly and
// their replacements, --diagnostics-address and --insecure-diagnostics, are not, so existing
// command lines keep working.
func resolveManagerOptions(fs *pflag.FlagSet) flags.ManagerOptions {
	opts := managerOptions
	if fs.Changed("metrics-bind-address") && !fs.Changed("diagnostics-address") {
		opts.DiagnosticsAddress = metricsAddr
	}
	if fs.Changed("metrics-secure") && !fs.Changed("insecure-diagnostics") {
		opts.InsecureDiagnostics = !secureMetrics
	}
	return opts
}

// resolveHealthProbeBindAddress returns the address the health probe endpoint binds to.
// --health-probe-bind-address takes precedence. The deprecated --health-addr is only
// honored when it is set explicitly and --health-probe-bind-address is not, so existing
// command lines that only pass --health-addr keep working.
func resolveHealthProbeBindAddress(fs *pflag.FlagSet) string {
	if fs.Changed("health-addr") && !fs.Changed("health-probe-bind-address") {
		return healthAddr
	}
	return probeAddr
}

// Add RBAC for the authorized diagnostics endpoint.
// +kubebuilder:rbac:groups=authentication.k8s.io,resources=tokenreviews,verbs=create
// +kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create

func main() {
	initFlags(pflag.CommandLine)
	pflag.CommandLine.AddGoFlagSet(flag.CommandLine)
	pflag.Parse()

	var watchNamespaces map[string]cache.Config
	if watchNamespace != "" {
		watchNamespaces = map[string]cache.Config{
			watchNamespace: {},
		}
		setupLog.Info("Watching cluster-api objects only in namespace for reconciliation", "namespace", watchNamespace)
	}

	if profilerAddress != "" {
		setupLog.Info("Profiler listening for requests", "profiler-address", profilerAddress)
		go func() {
			server := &http.Server{
				Addr: profilerAddress,

				// Timeouts
				ReadTimeout:       60 * time.Second,
				ReadHeaderTimeout: 60 * time.Second,
				WriteTimeout:      60 * time.Second,
				IdleTimeout:       60 * time.Second,
			}
			err := server.ListenAndServe()
			if err != nil {
				setupLog.Error(err, "listen and serve error")
			}
		}()
	}

	ctrl.SetLogger(klog.Background())
	ctx := ctrl.SetupSignalHandler()

	// Machine and cluster operations can create enough events to trigger the event recorder spam filter
	// Setting the burst size higher ensures all events will be recorded and submitted to the API
	broadcaster := cgrecord.NewBroadcasterWithCorrelatorOptions(cgrecord.CorrelatorOptions{
		BurstSize: 100,
	})

	restConfig := ctrl.GetConfigOrDie()
	restConfig.QPS = restConfigQPS
	restConfig.Burst = restConfigBurst

	tlsOpts, metricsOptions, err := flags.GetManagerOptions(resolveManagerOptions(pflag.CommandLine))
	if err != nil {
		setupLog.Error(err, "Unable to start manager: invalid flags")
		os.Exit(1)
	}

	// Create watchers for metrics and webhooks certificates
	var metricsCertWatcher, webhookCertWatcher *certwatcher.CertWatcher

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts

	if len(webhookCertPath) > 0 {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

		var err error
		webhookCertWatcher, err = certwatcher.New(
			filepath.Join(webhookCertPath, webhookCertName),
			filepath.Join(webhookCertPath, webhookCertKey),
		)
		if err != nil {
			setupLog.Error(err, "Failed to initialize webhook certificate watcher")
			os.Exit(1)
		}

		webhookTLSOpts = append(webhookTLSOpts, func(config *tls.Config) {
			config.GetCertificate = webhookCertWatcher.GetCertificate
		})
	}

	webhookServer := webhook.NewServer(webhook.Options{
		TLSOpts: webhookTLSOpts,
		Port:    webhookPort,
	})

	// The diagnostics endpoint serves metrics, and unless --insecure-diagnostics is set, it serves
	// them over HTTPS behind authentication and authorization, together with pprof and log level
	// endpoints. The RBAC is configured in 'config/rbac/kustomization.yaml'.
	metricsServerOptions := *metricsOptions

	if len(metricsCertPath) > 0 && metricsServerOptions.SecureServing {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		var err error
		metricsCertWatcher, err = certwatcher.New(
			filepath.Join(metricsCertPath, metricsCertName),
			filepath.Join(metricsCertPath, metricsCertKey),
		)
		if err != nil {
			setupLog.Error(err, "to initialize metrics certificate watcher", "error", err)
			os.Exit(1)
		}

		metricsServerOptions.TLSOpts = append(metricsServerOptions.TLSOpts, func(config *tls.Config) {
			config.GetCertificate = metricsCertWatcher.GetCertificate
		})
	}

	healthProbeBindAddress := resolveHealthProbeBindAddress(pflag.CommandLine)

	mgr, err := ctrl.NewManager(restConfig, ctrl.Options{
		Scheme:                     scheme,
		Metrics:                    metricsServerOptions,
		LeaderElection:             enableLeaderElection,
		LeaderElectionID:           "controller-leader-election-capdo",
		LeaderElectionNamespace:    leaderElectionNamespace,
		LeaseDuration:              &leaderElectionLeaseDuration,
		RenewDeadline:              &leaderElectionRenewDeadline,
		RetryPeriod:                &leaderElectionRetryPeriod,
		LeaderElectionResourceLock: resourcelock.LeasesResourceLock,
		Cache: cache.Options{
			DefaultNamespaces: watchNamespaces,
			SyncPeriod:        &syncPeriod,
		},
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: healthProbeBindAddress,
		// The manager runs for the lifetime of the process, so the goroutine leak this option is
		// deprecated for does not apply. Keep it for the higher event burst size configured above.
		EventBroadcaster: broadcaster, //nolint:staticcheck
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	dnsresolver, err := dnsresolver.NewDNSResolver()
	if err != nil {
		setupLog.Error(err, "unable to create dns resolver")
		os.Exit(1)
	}

	dnsutil.InitFromDNSResolver(dnsresolver)

	if err = (&capdocontroller.DOClusterReconciler{
		Client:           mgr.GetClient(),
		Recorder:         mgr.GetEventRecorderFor("docluster-controller"),
		ReconcileTimeout: reconcileTimeout,
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{
		MaxConcurrentReconciles: maxConcurrentReconcilesCluster,
	}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "DOCluster")
		os.Exit(1)
	}
	if err = (&capdocontroller.DOMachineReconciler{
		Client:             mgr.GetClient(),
		Recorder:           mgr.GetEventRecorderFor("domachine-controller"),
		ReconcileTimeout:   reconcileTimeout,
		EnableAntiAffinity: enableAntiAffinity,
		WatchFilterValue:   watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{
		MaxConcurrentReconciles: maxConcurrentReconcilesMachine,
	}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "DOMachine")
		os.Exit(1)
	}

	if err := (&infrawebhooks.DOClusterWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "DOCluster")
		os.Exit(1)
	}

	if err = (&infrawebhooks.DOClusterTemplateWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "DOClusterTemplate")
		os.Exit(1)
	}

	if err := (&infrawebhooks.DOMachineWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "DOMachine")
		os.Exit(1)
	}

	if err := (&infrawebhooks.DOMachineTemplateWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "DOMachineTemplate")
		os.Exit(1)
	}

	// +kubebuilder:scaffold:builder

	if err := mgr.AddReadyzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create ready check")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create health check")
		os.Exit(1)
	}

	if metricsCertWatcher != nil {
		setupLog.Info("Adding metrics certificate watcher to manager")
		if err := mgr.Add(metricsCertWatcher); err != nil {
			setupLog.Error(err, "unable to add metrics certificate watcher to manager")
			os.Exit(1)
		}
	}

	if webhookCertWatcher != nil {
		setupLog.Info("Adding webhook certificate watcher to manager")
		if err := mgr.Add(webhookCertWatcher); err != nil {
			setupLog.Error(err, "unable to add webhook certificate watcher to manager")
			os.Exit(1)
		}
	}

	setupLog.Info("starting manager", "version", version.Get().String(), "extended_info", version.Get())
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}
