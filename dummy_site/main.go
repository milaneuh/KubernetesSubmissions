package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
	"k8s.io/client-go/util/workqueue"
)

func loadConfig() (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	kubeconfig := filepath.Join(homedir.HomeDir(), ".kube", "config")
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// 1. Load Kubernetes config and build both clients
	cfg, err := loadConfig()
	if err != nil {
		slog.Error("failed to load kubeconfig", "err", err)
		os.Exit(1)
	}
	dynClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		slog.Error("failed to create dynamic client", "err", err)
		os.Exit(1)
	}
	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		slog.Error("failed to create kubernetes clientset", "err", err)
		os.Exit(1)
	}

	// 2. Point the Dynamic SharedInformer at our DummySite GVR
	gvr := schema.GroupVersionResource{Group: "stable.dwk", Version: "v1", Resource: "dummysites"}
	factory := dynamicinformer.NewFilteredDynamicSharedInformerFactory(dynClient, 0, metav1.NamespaceAll, nil)
	informer := factory.ForResource(gvr).Informer()
	lister := factory.ForResource(gvr).Lister()

	// 3. Create a deduplicating, rate-limited queue of "namespace/name" keys
	queue := workqueue.NewTypedRateLimitingQueue(workqueue.DefaultTypedControllerRateLimiter[string]())
	defer queue.ShutDown()

	// Unblock queue.Get() when SIGINT/SIGTERM cancels ctx
	go func() {
		<-ctx.Done()
		queue.ShutDown()
	}()

	// 4. Register event handlers BEFORE starting the informer
	enqueue := func(obj any) {
		if key, err := cache.DeletionHandlingMetaNamespaceKeyFunc(obj); err == nil {
			queue.Add(key)
		}
	}
	if _, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    enqueue,
		UpdateFunc: func(_, newObj any) { enqueue(newObj) },
		DeleteFunc: enqueue,
	}); err != nil {
		slog.Error("failed to add event handler", "err", err)
		os.Exit(1)
	}

	// 5. Start List-Watch and wait for initial cache sync
	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), informer.HasSynced) {
		slog.Error("timed out waiting for informer cache sync")
		os.Exit(1)
	}
	slog.Info("dummysite controller synced and watching")

	// 6. Worker loop: runs until queue shuts down on SIGINT/SIGTERM
	for processNextItem(ctx, clientset, lister, queue) {
	}
	slog.Info("dummysite controller stopped cleanly")
}

func processNextItem(
	ctx context.Context,
	clientset kubernetes.Interface,
	lister cache.GenericLister,
	queue workqueue.TypedRateLimitingInterface[string],
) bool {
	key, shutdown := queue.Get()
	if shutdown {
		return false
	}
	defer queue.Done(key)

	if err := reconcile(ctx, clientset, lister, key); err != nil {
		slog.Error("reconcile failed, requeuing", "key", key, "err", err)
		queue.AddRateLimited(key)
		return true
	}

	slog.Info("reconciled dummysite", "key", key)
	queue.Forget(key)
	return true
}
