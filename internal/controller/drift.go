package controller

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/application"
	sh "github.com/ude-p/kalp/internal/shared"
)

type resourceKey struct {
	gvk       schema.GroupVersionKind
	namespace string
	name      string
}

func (r *ApplicationReconciler) enqueueResource(_ context.Context, obj client.Object) []reconcile.Request {
	managed := obj.GetLabels()[sh.LabelManagedBy] == sh.ManagedByConfig ||
		obj.GetAnnotations()[sh.AnnotationAppliedHash] != ""

	var key resourceKey
	if managed {
		gvk, err := apiutil.GVKForObject(obj, r.Scheme)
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
			r.mu.Lock()
			if r.pending == nil {
				r.pending = map[types.NamespacedName]map[resourceKey]struct{}{}
			}
			if r.pending[appKey] == nil {
				r.pending[appKey] = map[resourceKey]struct{}{}
			}
			r.pending[appKey][key] = struct{}{}
			r.mu.Unlock()
		}

		requests = append(requests, reconcile.Request{NamespacedName: appKey})
	}
	return requests
}

func (r *ApplicationReconciler) checkPendingDrift(ctx context.Context, app *v1alpha1.Application) error {
	appKey := client.ObjectKeyFromObject(app)

	r.mu.Lock()
	keys := make([]resourceKey, 0, len(r.pending[appKey]))
	for key := range r.pending[appKey] {
		keys = append(keys, key)
	}
	r.mu.Unlock()
	if len(keys) == 0 {
		return nil
	}

	drifted := false
	message := ""
	for _, key := range keys {
		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(key.gvk)
		err := r.reader.Get(ctx, types.NamespacedName{Namespace: key.namespace, Name: key.name}, live)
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

		hash, err := application.Fingerprint(live)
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
			Type:               conditionDriftDetected,
			Status:             metav1.ConditionTrue,
			Reason:             "ManagedResourceChanged",
			Message:            message,
			ObservedGeneration: app.Generation,
		})
	} else {
		changed = apimeta.RemoveStatusCondition(&app.Status.Conditions, conditionDriftDetected)
	}
	if changed {
		if err := r.Status().Update(ctx, app); err != nil {
			return fmt.Errorf("update drift status: %w", err)
		}
	}

	r.mu.Lock()
	for _, key := range keys {
		delete(r.pending[appKey], key)
	}
	if len(r.pending[appKey]) == 0 {
		delete(r.pending, appKey)
	}
	r.mu.Unlock()

	return nil
}
