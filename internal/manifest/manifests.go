package manifest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
)

const reconcileInterval = time.Minute

type Manifests struct {
	client client.Client
	scheme *runtime.Scheme
	mapper apimeta.RESTMapper
}

func New(
	c client.Client,
	scheme *runtime.Scheme,
	mapper apimeta.RESTMapper,
) *Manifests {
	return &Manifests{
		client: c,
		scheme: scheme,
		mapper: mapper,
	}
}

func (m *Manifests) Validate(namespace string, files map[string][]byte) error {
	if len(files) == 0 {
		return nil
	}
	if m.mapper == nil {
		return errors.New("REST mapper is required to validate manifests")
	}

	var errs []error
	for _, name := range slices.Sorted(maps.Keys(files)) {
		decoder := k8syaml.NewYAMLOrJSONDecoder(bytes.NewReader(files[name]), 4096)
		for {
			object := &unstructured.Unstructured{}
			err := decoder.Decode(object)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("decode manifests/%s: %w", name, err))
				break
			}
			if len(object.Object) == 0 {
				continue
			}

			objectNamespace, _, err := unstructured.NestedString(object.Object, "metadata", "namespace")
			if err != nil {
				errs = append(errs, fmt.Errorf("manifests/%s: metadata.namespace is not a string", name))
				continue
			}
			if objectNamespace != "" && objectNamespace != namespace {
				errs = append(errs, fmt.Errorf("manifests/%s: namespace %q does not match %q", name, objectNamespace, namespace))
			}

			gvk := object.GroupVersionKind()
			mapping, err := m.mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
			if err != nil {
				errs = append(errs, fmt.Errorf("manifests/%s: resolve %s: %w", name, gvk, err))
				continue
			}
			if mapping.Scope.Name() != apimeta.RESTScopeNameNamespace {
				errs = append(errs, fmt.Errorf("manifests/%s: %s %q is cluster-scoped", name, object.GetKind(), object.GetName()))
			}
		}
	}

	return errors.Join(errs...)
}

func (m *Manifests) Reconcile(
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
		kustomization.Spec.Interval = metav1.Duration{Duration: reconcileInterval}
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
