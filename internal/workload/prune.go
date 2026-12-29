package workload

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/appconfig"
	sh "github.com/ude-p/kalp/internal/shared"
)

type managedResource struct {
	object func() client.Object
	list   func() client.ObjectList
}

var managedResources = []managedResource{
	{func() client.Object { return &corev1.ConfigMap{} }, func() client.ObjectList { return &corev1.ConfigMapList{} }},
	{func() client.Object { return &corev1.Secret{} }, func() client.ObjectList { return &corev1.SecretList{} }},
	{func() client.Object { return &corev1.PersistentVolumeClaim{} }, func() client.ObjectList { return &corev1.PersistentVolumeClaimList{} }},
	{func() client.Object { return &appsv1.Deployment{} }, func() client.ObjectList { return &appsv1.DeploymentList{} }},
	{func() client.Object { return &appsv1.StatefulSet{} }, func() client.ObjectList { return &appsv1.StatefulSetList{} }},
	{func() client.Object { return &batchv1.Job{} }, func() client.ObjectList { return &batchv1.JobList{} }},
	{func() client.Object { return &corev1.Service{} }, func() client.ObjectList { return &corev1.ServiceList{} }},
	{func() client.Object { return &networkingv1.Ingress{} }, func() client.ObjectList { return &networkingv1.IngressList{} }},
}

// ManagedObjects returns one empty object for each resource kind Kalp generates.
func ManagedObjects() []client.Object {
	objects := make([]client.Object, 0, len(managedResources))
	for _, resource := range managedResources {
		objects = append(objects, resource.object())
	}
	return objects
}

func managedResourceLists() []client.ObjectList {
	lists := make([]client.ObjectList, 0, len(managedResources))
	for _, resource := range managedResources {
		lists = append(lists, resource.list())
	}
	return lists
}

func (w *Manager) pruneConfig(ctx context.Context, app *v1alpha1.Application, plan appconfig.Plan) error {
	selector := client.MatchingLabels{
		sh.LabelApplication: app.Name,
		sh.LabelManagedBy:   sh.ManagedByConfig,
	}
	desiredBuildID := sh.BuildID(plan.BuildHash)

	for _, list := range managedResourceLists() {
		if err := w.client.List(ctx, list, client.InNamespace(app.Namespace), selector); err != nil {
			return err
		}
		items, err := apimeta.ExtractList(list)
		if err != nil {
			return err
		}
		for _, item := range items {
			object, ok := item.(client.Object)
			if !ok {
				continue
			}
			labels := object.GetLabels()
			stale := labels[sh.LabelConfigHash] != plan.ConfigVersion
			if !stale && desiredBuildID != "" && labels[sh.LabelBuildID] != "" {
				stale = labels[sh.LabelBuildID] != desiredBuildID
			}
			if !stale {
				continue
			}
			if err := w.client.Delete(ctx, object); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("prune %q: %w", object.GetName(), err)
			}
		}
	}
	return nil
}
