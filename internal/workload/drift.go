package workload

import (
	"context"
	"fmt"
	"sync"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

type resourceKey struct {
	gvk       schema.GroupVersionKind
	namespace string
	name      string
}

type DriftManager struct {
	client client.Client
	reader client.Reader
	scheme *runtime.Scheme

	mu      sync.Mutex
	pending map[types.NamespacedName]map[resourceKey]struct{}
}

func NewDrift(c client.Client, reader client.Reader, scheme *runtime.Scheme) *DriftManager {
	return &DriftManager{
		client: c,
		reader: reader,
		scheme: scheme,
	}
}

func (m *DriftManager) EnqueueResource(_ context.Context, obj client.Object) []reconcile.Request {
	managed := obj.GetLabels()[sh.LabelManagedBy] == sh.ManagedByConfig ||
		obj.GetAnnotations()[sh.AnnotationAppliedHash] != ""

	var key resourceKey
	if managed {
		gvk, err := apiutil.GVKForObject(obj, m.scheme)
		if err != nil {
			return nil
		}
		key = resourceKey{gvk: gvk, namespace: obj.GetNamespace(), name: obj.GetName()}
	}

	var requests []reconcile.Request
	for _, owner := range obj.GetOwnerReferences() {
		if owner.Kind != "Application" || owner.APIVersion != v1alpha1.GroupVersion.String() {
			continue
		}

		appKey := types.NamespacedName{Namespace: obj.GetNamespace(), Name: owner.Name}
		if managed {
			m.mu.Lock()
			if m.pending == nil {
				m.pending = map[types.NamespacedName]map[resourceKey]struct{}{}
			}
			if m.pending[appKey] == nil {
				m.pending[appKey] = map[resourceKey]struct{}{}
			}
			m.pending[appKey][key] = struct{}{}
			m.mu.Unlock()
		}

		requests = append(requests, reconcile.Request{NamespacedName: appKey})
	}
	return requests
}

func (m *DriftManager) CheckPending(ctx context.Context, app *v1alpha1.Application) error {
	appKey := client.ObjectKeyFromObject(app)

	m.mu.Lock()
	keys := make([]resourceKey, 0, len(m.pending[appKey]))
	for key := range m.pending[appKey] {
		keys = append(keys, key)
	}
	m.mu.Unlock()
	if len(keys) == 0 {
		return nil
	}

	drifted := false
	message := ""
	for _, key := range keys {
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(key.gvk)
		err := m.reader.Get(ctx, types.NamespacedName{Namespace: key.namespace, Name: key.name}, live)
		if apierrors.IsNotFound(err) {
			if !drifted {
				drifted = true
				message = fmt.Sprintf("%s %q was deleted", key.gvk.Kind, key.name)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("get %s %q: %w", key.gvk.Kind, key.name, err)
		}

		hash, err := Fingerprint(live)
		if err != nil {
			return err
		}
		if live.GetAnnotations()[sh.AnnotationAppliedHash] != hash {
			if !drifted {
				drifted = true
				message = fmt.Sprintf("%s %q changed outside Kalp", key.gvk.Kind, key.name)
			}
		}
	}

	changed := false
	if drifted {
		changed = apimeta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
			Type:               sh.ConditionDriftDetected,
			Status:             metav1.ConditionTrue,
			Reason:             "ManagedResourceChanged",
			Message:            message,
			ObservedGeneration: app.Generation,
		})
	} else {
		changed = apimeta.RemoveStatusCondition(&app.Status.Conditions, sh.ConditionDriftDetected)
	}
	if changed {
		if err := m.client.Status().Update(ctx, app); err != nil {
			return fmt.Errorf("update drift status: %w", err)
		}
	}

	m.mu.Lock()
	for _, key := range keys {
		delete(m.pending[appKey], key)
	}
	if len(m.pending[appKey]) == 0 {
		delete(m.pending, appKey)
	}
	m.mu.Unlock()

	return nil
}
