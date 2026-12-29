// Package manifest manages the Flux Kustomization for raw manifests.
package manifest

import (
	"context"
	"fmt"

	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

type Manager struct {
	client client.Client
	scheme *runtime.Scheme
}

func New(
	c client.Client,
	scheme *runtime.Scheme,
) *Manager {
	return &Manager{
		client: c,
		scheme: scheme,
	}
}

func (m *Manager) Reconcile(
	ctx context.Context,
	app *v1alpha1.Application,
	gitRepo *sourcev1.GitRepository,
	files map[string][]byte,
) (bool, error) {
	changed := false
	if files != nil {
		hasManifests := len(files) > 0
		if app.Status.HasManifests != hasManifests {
			app.Status.HasManifests = hasManifests
			changed = true
		}
	}

	kustomization := &kustomizev1.Kustomization{}
	kustomization.Name = "kalp-" + app.Name
	kustomization.Namespace = app.Namespace

	if !app.Status.HasManifests {
		if err := m.client.Get(ctx, client.ObjectKeyFromObject(kustomization), kustomization); err != nil {
			if apierrors.IsNotFound(err) {
				return changed, nil
			}
			return false, fmt.Errorf("get kustomization: %w", err)
		}
		if !metav1.IsControlledBy(kustomization, app) {
			return false, fmt.Errorf("kustomization %q is not controlled by application %q", kustomization.Name, app.Name)
		}
		if err := m.client.Delete(ctx, kustomization); err != nil && !apierrors.IsNotFound(err) {
			return false, fmt.Errorf("delete kustomization: %w", err)
		}
		return changed, nil
	}

	_, err := controllerutil.CreateOrUpdate(ctx, m.client, kustomization, func() error {
		kustomization.Spec.Interval = metav1.Duration{Duration: sh.FluxReconcileInterval}
		kustomization.Spec.Path = "./.kalp/manifests"
		kustomization.Spec.Prune = true
		kustomization.Spec.TargetNamespace = app.Namespace
		kustomization.Spec.SourceRef = kustomizev1.CrossNamespaceSourceReference{
			APIVersion: sourcev1.GroupVersion.String(),
			Kind:       sourcev1.GitRepositoryKind,
			Name:       gitRepo.Name,
			Namespace:  app.Namespace,
		}
		return ctrl.SetControllerReference(app, kustomization, m.scheme)
	})
	if err != nil {
		return false, fmt.Errorf("reconcile kustomization: %w", err)
	}
	return changed, nil
}
