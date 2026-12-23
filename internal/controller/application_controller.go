package controller

import (
	"context"
	"errors"
	"time"

	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
)

const (
	fluxInterval   = time.Minute
	conditionReady = "Ready"
)

type ApplicationReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *ApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	app := &v1alpha1.Application{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	buildChanged, err := r.observeBuild(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}

	privateKey, err := r.loadPrivateKey(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}

	if buildChanged {
		if err := r.Status().Update(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
	}

	if err := r.syncBuildImages(ctx, app); err != nil {
		return ctrl.Result{}, err
	}

	name, err := repositoryName(app.Spec.Repository.URL, app.Spec.Repository.Branch)
	if err != nil {
		return r.fail(ctx, app, "InvalidRepositoryURL", err)
	}

	gitRepo := &sourcev1.GitRepository{}
	gitRepo.Name = name
	gitRepo.Namespace = app.Namespace
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, gitRepo, func() error {
		gitRepo.Spec.URL = app.Spec.Repository.URL
		gitRepo.Spec.Reference = &sourcev1.GitRepositoryRef{Branch: app.Spec.Repository.Branch}
		gitRepo.Spec.Interval = metav1.Duration{Duration: fluxInterval}
		if app.Spec.Repository.SecretRef != nil && app.Spec.Repository.SecretRef.Name != "" {
			gitRepo.Spec.SecretRef = &meta.LocalObjectReference{Name: app.Spec.Repository.SecretRef.Name}
		} else {
			gitRepo.Spec.SecretRef = nil
		}
		return ctrl.SetControllerReference(app, gitRepo, r.Scheme)
	}); err != nil {
		var owned *controllerutil.AlreadyOwnedError
		if apierrors.IsAlreadyExists(err) || errors.As(err, &owned) {
			return r.fail(ctx, app, "DuplicateRepository", err)
		}
		return ctrl.Result{}, err
	}

	art, ok := readyArtifact(gitRepo)
	if !ok {
		klog.InfoS("waiting for artifact", "gitRepository", gitRepo.Name)
		return ctrl.Result{}, nil
	}
	if app.Status.ProcessedRevision != art.Revision {
		source, err := art.Fetch(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}

		klog.InfoS("fetched artifact", "gitRepository", gitRepo.Name, "revision", art.Revision)
		configChanged := false
		if source.ConfigHash != app.Status.ConfigHash {
			configBuildHash := source.BuildHash
			if app.Status.BuildHash != "" {
				configBuildHash = app.Status.BuildHash
			}
			applied, err := r.reconcileConfig(ctx, app, source, privateKey, configBuildHash)
			if err != nil {
				return ctrl.Result{}, err
			}
			if !applied {
				return ctrl.Result{}, nil
			}
			app.Status.ConfigHash = source.ConfigHash
			configChanged = true
		}
		if source.BuildHash != app.Status.BuildHash {
			started, err := r.reconcileBuild(ctx, app, art, source.BuildHash, source.HasDockerfile)
			if err != nil {
				return ctrl.Result{}, err
			}
			if !started {
				if configChanged {
					if err := r.Status().Update(ctx, app); err != nil {
						return ctrl.Result{}, err
					}
				}
				return ctrl.Result{}, nil
			}
		}
		app.Status.ProcessedRevision = art.Revision
		if err := r.Status().Update(ctx, app); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

// fail records a configuration problem in status and stops reconciling, so
// controller-runtime does not retry an input that cannot become valid on its own.
func (r *ApplicationReconciler) fail(ctx context.Context, app *v1alpha1.Application, reason string, cause error) (ctrl.Result, error) {
	apimeta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type:               conditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             reason,
		Message:            cause.Error(),
		ObservedGeneration: app.Generation,
	})
	if err := r.Status().Update(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *ApplicationReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Application{}).
		Owns(&sourcev1.GitRepository{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
