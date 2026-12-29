package controller

import (
	"context"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

// fail records a configuration problem in status and stops reconciling, so
// controller-runtime does not retry an input that cannot become valid on its own.
func (r *ApplicationReconciler) fail(ctx context.Context, app *v1alpha1.Application, reason string, cause error) (ctrl.Result, error) {
	changed := apimeta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type:               sh.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             reason,
		Message:            cause.Error(),
		ObservedGeneration: app.Generation,
	})
	if !changed {
		return ctrl.Result{}, nil
	}
	if err := r.Status().Update(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func setReady(app *v1alpha1.Application) bool {
	return apimeta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type:               sh.ConditionReady,
		Status:             metav1.ConditionTrue,
		Reason:             "Ready",
		Message:            "Application is ready",
		ObservedGeneration: app.Generation,
	})
}
