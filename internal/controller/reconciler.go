// Package controller coordinates the Application reconciliation pipeline.
package controller

import (
	"context"

	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/workload"
)

type ApplicationReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	reader client.Reader
	mapper apimeta.RESTMapper
	drift  *workload.DriftManager
}

func (r *ApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	app := &v1alpha1.Application{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.drift.CheckPending(ctx, app); err != nil {
		return ctrl.Result{}, err
	}

	return r.reconcilePipeline(ctx, app)
}

func (r *ApplicationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.reader == nil {
		r.reader = mgr.GetAPIReader()
	}
	if r.mapper == nil {
		r.mapper = mgr.GetRESTMapper()
	}
	if r.drift == nil {
		r.drift = workload.NewDrift(r.Client, r.reader, r.Scheme)
	}
	controllerBuilder := ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Application{}).
		Owns(&sourcev1.GitRepository{}).
		Owns(&kustomizev1.Kustomization{}).
		Owns(&v1alpha1.Build{})

	for _, object := range workload.ManagedObjects() {
		controllerBuilder = controllerBuilder.Watches(
			object,
			handler.EnqueueRequestsFromMapFunc(r.drift.EnqueueResource),
		)
	}

	return controllerBuilder.Complete(r)
}
