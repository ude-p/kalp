package controller

import (
	"context"
	"errors"
	"sync"
	"time"

	kustomizev1 "github.com/fluxcd/kustomize-controller/api/v1"
	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/application"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/build"
	"github.com/ude-p/kalp/internal/manifest"
	sh "github.com/ude-p/kalp/internal/shared"
)

const (
	fluxInterval           = time.Minute
	conditionReady         = sh.ConditionReady
	conditionDriftDetected = sh.ConditionDriftDetected
)

type ApplicationReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	reader            client.Reader
	mapper            apimeta.RESTMapper

	mu      sync.Mutex
	pending map[types.NamespacedName]map[resourceKey]struct{}
}

// Reconcile drives one Application toward its desired state.
//
// The flow is:
//  1. Fetch the Application. If it is gone, stop.
//  2. Observe completed build Jobs and load the private key.
//  3. Sync workload images. If a build changed, update status.
//  4. Create or update the Flux GitRepository and Kustomization.
//  5. Wait for a ready artifact.
//  6. If the artifact revision changed, fetch and validate the bundle, apply
//     configuration when the configuration hash changed, start a build when the
//     build hash changed, and record the processed revision.
func (r *ApplicationReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	app := &v1alpha1.Application{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.checkPendingDrift(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	driftDetected := apimeta.IsStatusConditionTrue(app.Status.Conditions, conditionDriftDetected)

	buildComponent := build.New(r.Client, r.Scheme, app)
	buildChanged, err := buildComponent.Observe(ctx)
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

	if err := buildComponent.SyncImages(ctx); err != nil {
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
		if app.Spec.Repository.SecretRef != "" {
			gitRepo.Spec.SecretRef = &meta.LocalObjectReference{Name: app.Spec.Repository.SecretRef}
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

	manifestComponent := manifest.New(r.Client, r.Scheme, r.mapper)
	art, ok := artifact.Ready(gitRepo)
	newRevision := ok && app.Status.ProcessedRevision != art.Revision
	repairDrift := ok && driftDetected

	var snapshot artifact.Snapshot
	var buildUnits []application.BuildUnit
	statusChanged := false
	if newRevision || repairDrift {
		snapshot, err = art.Fetch(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}

		workloadComponent := application.New(r.Client, r.reader, r.Scheme, app)
		if err := workloadComponent.Validate(snapshot, privateKey); err != nil {
			if configErr, ok := errors.AsType[*application.Error](err); ok {
				return r.fail(ctx, app, configErr.Reason, configErr.Err)
			}
			return ctrl.Result{}, err
		}
		if newRevision {
			if err := manifestComponent.Validate(app.Namespace, snapshot.ManifestFiles); err != nil {
				return ctrl.Result{}, err
			}
			buildUnits, err = workloadComponent.BuildUnits()
			if err != nil {
				return r.fail(ctx, app, "InvalidBuild", err)
			}
			if err := buildComponent.Validate(snapshot, buildUnits); err != nil {
				return r.fail(ctx, app, "InvalidBuild", err)
			}
			klog.InfoS("fetched artifact", "gitRepository", gitRepo.Name, "revision", art.Revision)
		}

		statusChanged, err = workloadComponent.Reconcile(ctx, snapshot, driftDetected)
		if err != nil {
			return ctrl.Result{}, err
		}
	}

	manifestFiles := snapshot.ManifestFiles
	if !newRevision {
		manifestFiles = nil
	}
	manifestChanged, err := manifestComponent.Reconcile(ctx, app, gitRepo, manifestFiles)
	if err != nil {
		return ctrl.Result{}, err
	}
	statusChanged = statusChanged || manifestChanged

	if !ok {
		klog.InfoS("waiting for artifact", "gitRepository", gitRepo.Name)
		return ctrl.Result{}, nil
	}
	if !newRevision {
		if statusChanged {
			if err := r.Status().Update(ctx, app); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	waiting, err := buildComponent.Reconcile(ctx, art, snapshot, buildUnits)
	if err != nil {
		return ctrl.Result{}, err
	}
	if waiting {
		if statusChanged {
			if err := r.Status().Update(ctx, app); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	app.Status.ProcessedRevision = art.Revision
	if err := r.Status().Update(ctx, app); err != nil {
		return ctrl.Result{}, err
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
	if r.reader == nil {
		r.reader = mgr.GetAPIReader()
	}
	if r.mapper == nil {
		r.mapper = mgr.GetRESTMapper()
	}
	controllerBuilder := ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Application{}).
		Owns(&sourcev1.GitRepository{}).
		Owns(&kustomizev1.Kustomization{})

	for _, object := range []client.Object{
		&corev1.ConfigMap{},
		&corev1.Secret{},
		&corev1.PersistentVolumeClaim{},
		&appsv1.Deployment{},
		&appsv1.StatefulSet{},
		&batchv1.Job{},
		&corev1.Service{},
		&networkingv1.Ingress{},
	} {
		controllerBuilder = controllerBuilder.Watches(
			object,
			handler.EnqueueRequestsFromMapFunc(r.enqueueResource),
		)
	}

	return controllerBuilder.Complete(r)
}
