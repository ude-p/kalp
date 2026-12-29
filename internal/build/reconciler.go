package build

import (
	"context"
	"fmt"
	"reflect"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

type Reconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	build := &v1alpha1.Build{}
	if err := r.Get(ctx, req.NamespacedName, build); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	before := build.DeepCopy()

	appName := build.Labels[sh.LabelApplication]
	if appName == "" {
		return ctrl.Result{}, fmt.Errorf("build %q is missing %s label", build.Name, sh.LabelApplication)
	}

	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(build.Namespace)); err != nil {
		return ctrl.Result{}, err
	}

	waiting := false
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if !metav1.IsControlledBy(job, build) || job.Annotations[sh.AnnotationBuildHash] == "" {
			continue
		}
		if job.Annotations[sh.AnnotationBuildHash] == build.Spec.BuildHash {
			continue
		}
		if job.Status.Succeeded > 0 {
			continue
		}
		if failed, _ := jobFailed(job); failed {
			continue
		}
		if job.DeletionTimestamp != nil {
			waiting = true
			continue
		}
		if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil {
			if !apierrors.IsNotFound(err) {
				return ctrl.Result{}, fmt.Errorf("cancel build job %q: %w", job.Name, err)
			}
			continue
		}
		waiting = true
	}
	if waiting {
		return r.updateStatus(ctx, build, before, observation{Message: "waiting for previous build jobs to stop"})
	}

	for _, unit := range build.Spec.Units {
		job := newBuildJob(build, appName, unit)
		if err := controllerutil.SetControllerReference(build, job, r.Scheme); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return ctrl.Result{}, fmt.Errorf("create build job %q: %w", job.Name, err)
		}
	}

	return r.updateStatus(ctx, build, before, observe(build, jobs.Items))
}

func (r *Reconciler) updateStatus(ctx context.Context, build *v1alpha1.Build, before *v1alpha1.Build, result observation) (ctrl.Result, error) {
	build.Status.ObservedGeneration = build.Generation
	build.Status.BuildHash = build.Spec.BuildHash
	build.Status.Images = result.Images

	condition := metav1.Condition{
		Type:               sh.ConditionReady,
		Status:             metav1.ConditionFalse,
		Reason:             "Building",
		Message:            "build jobs are running",
		ObservedGeneration: build.Generation,
	}
	if result.Failed {
		condition.Reason = "Failed"
		condition.Message = result.Message
	} else if result.Ready {
		condition.Status = metav1.ConditionTrue
		condition.Reason = "Ready"
		condition.Message = "build completed"
	} else if result.Message != "" {
		condition.Message = result.Message
	}
	apimeta.SetStatusCondition(&build.Status.Conditions, condition)

	if reflect.DeepEqual(build.Status, before.Status) {
		return ctrl.Result{}, nil
	}
	if err := r.Status().Update(ctx, build); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Build{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
