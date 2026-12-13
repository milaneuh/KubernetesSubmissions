package main

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
)

var gvk = schema.GroupVersionKind{
	Group:   "stable.dwk",
	Version: "v1",
	Kind:    "DummySite",
}

// Reconcile one DummySite key ("namespace/name")
func reconcile(ctx context.Context, clientset kubernetes.Interface, lister cache.GenericLister, key string) error {
	ns, name, err := cache.SplitMetaNamespaceKey(key)
	if err != nil {
		return err
	}

	obj, err := lister.ByNamespace(ns).Get(name)
	if apierrors.IsNotFound(err) {
		return nil // Deleted — OwnerReferences clean up Deployment & Service!
	}
	if err != nil {
		return err
	}

	u := obj.(*unstructured.Unstructured)
	url, found, err := unstructured.NestedString(u.Object, "spec", "website_url")
	if err != nil || !found {
		return fmt.Errorf("missing spec.website_url")
	}

	ownerRef := *metav1.NewControllerRef(u, gvk) // Links children to parent UID
	desiredDeploy := buildDeployment(name, url, ownerRef)
	desiredSvc := buildService(name, ownerRef)

	// Idempotent Deployment: Create if NotFound, else Update if URL changed
	existing, err := clientset.AppsV1().Deployments(ns).Get(ctx, desiredDeploy.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		if _, err = clientset.AppsV1().Deployments(ns).Create(ctx, desiredDeploy, metav1.CreateOptions{}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if existing.Annotations["dummysite/url"] != url {
		desiredDeploy.ResourceVersion = existing.ResourceVersion
		if _, err = clientset.AppsV1().Deployments(ns).Update(ctx, desiredDeploy, metav1.UpdateOptions{}); err != nil {
			return err
		}
	}

	// Idempotent Service: Create if NotFound
	_, err = clientset.CoreV1().Services(ns).Get(ctx, desiredSvc.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		if _, err = clientset.CoreV1().Services(ns).Create(ctx, desiredSvc, metav1.CreateOptions{}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	return nil
}

func buildDeployment(name, url string, ownerRef metav1.OwnerReference) *appsv1.Deployment {
	replicas := int32(1)
	labels := map[string]string{"dummysite": name}

	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:            name + "-web",
			Annotations:     map[string]string{"dummysite/url": url},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					InitContainers: []corev1.Container{
						{
							Name:  "fetch-html",
							Image: "curlimages/curl:latest",
							// -A sets a User-Agent (Wikipedia blocks bare curl without one)
							Args: []string{"-sSL", "-A", "dummysite-controller/1.0", url, "-o", "/html/index.html"},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "html", MountPath: "/html"},
							},
						},
					},
					Containers: []corev1.Container{
						{
							Name:  "nginx",
							Image: "nginx:alpine",
							Ports: []corev1.ContainerPort{{ContainerPort: 80}},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "html", MountPath: "/usr/share/nginx/html"},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name:         "html",
							VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
						},
					},
				},
			},
		},
	}
}

func buildService(name string, ownerRef metav1.OwnerReference) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:            name + "-svc",
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"dummysite": name},
			Ports: []corev1.ServicePort{
				{Port: 80, TargetPort: intstr.FromInt32(80)},
			},
		},
	}
}
