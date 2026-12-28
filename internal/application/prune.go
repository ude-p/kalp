package application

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
	sh "github.com/ude-p/kalp/internal/shared"
)

func (w *Workload) pruneConfig(ctx context.Context, app *v1alpha1.Application, configVersion string) error {
	lists := []client.ObjectList{
		&corev1.ConfigMapList{},
		&corev1.SecretList{},
		&corev1.PersistentVolumeClaimList{},
		&appsv1.DeploymentList{},
		&appsv1.StatefulSetList{},
		&batchv1.JobList{},
		&corev1.ServiceList{},
		&networkingv1.IngressList{},
	}
	selector := client.MatchingLabels{
		sh.LabelApplication: app.Name,
		sh.LabelManagedBy:   sh.ManagedByConfig,
	}

	for _, list := range lists {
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
			if object.GetLabels()[sh.LabelConfigHash] == configVersion {
				continue
			}
			if err := w.client.Delete(ctx, object); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("prune %q: %w", object.GetName(), err)
			}
		}
	}
	return nil
}
