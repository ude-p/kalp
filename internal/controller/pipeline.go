package controller

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/appconfig"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/keyring"
	"github.com/ude-p/kalp/internal/manifest"
	sh "github.com/ude-p/kalp/internal/shared"
	"github.com/ude-p/kalp/internal/source"
	"github.com/ude-p/kalp/internal/workload"
)

func (r *ApplicationReconciler) reconcilePipeline(ctx context.Context, app *v1alpha1.Application) (ctrl.Result, error) {
	driftDetected := apimeta.IsStatusConditionTrue(app.Status.Conditions, sh.ConditionDriftDetected)

	privateKey, err := r.loadPrivateKey(ctx, app)
	if err != nil {
		return ctrl.Result{}, err
	}

	sourceManager := source.New(r.Client, r.Scheme)
	sourceResult, err := sourceManager.Reconcile(ctx, app)
	if err != nil {
		if sourceErr, ok := errors.AsType[*source.Error](err); ok {
			return r.fail(ctx, app, sourceErr.Reason, sourceErr.Err)
		}
		return ctrl.Result{}, err
	}
	gitRepo := sourceResult.Repository

	manifestComponent := manifest.New(r.Client, r.Scheme)
	art := sourceResult.Artifact
	ok := sourceResult.Ready
	newRevision := ok && app.Status.ProcessedRevision != art.Revision
	repairDrift := ok && driftDetected

	var snapshot artifact.Snapshot
	statusChanged := false
	if newRevision || repairDrift {
		snapshot, err = art.Fetch(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}

		configComponent := appconfig.New(r.Scheme, app)
		if err := configComponent.Validate(snapshot, privateKey); err != nil {
			if configErr, ok := errors.AsType[*appconfig.Error](err); ok {
				return r.fail(ctx, app, configErr.Reason, configErr.Err)
			}
			return ctrl.Result{}, err
		}

		previousBuildHash := app.Status.BuildHash
		buildHash := app.Status.BuildHash
		if newRevision {
			if err := artifact.Validate(r.mapper, app.Namespace, snapshot.ManifestFiles); err != nil {
				return ctrl.Result{}, err
			}
			units, desiredBuildHash, err := configComponent.BuildUnits(snapshot)
			if err != nil {
				return r.fail(ctx, app, "InvalidBuild", err)
			}
			if len(units) == 0 {
				if err := r.deleteBuild(ctx, app); err != nil {
					return ctrl.Result{}, err
				}
				if app.Status.BuildHash != "" {
					app.Status.BuildHash = ""
					statusChanged = true
				}
				buildHash = ""
			} else {
				build, err := r.ensureBuild(ctx, app, art, desiredBuildHash, units)
				if err != nil {
					return ctrl.Result{}, err
				}
				if build.Status.ObservedGeneration != build.Generation || build.Status.BuildHash != desiredBuildHash {
					klog.InfoS("waiting for build", "build", build.Name)
					return ctrl.Result{}, nil
				}
				condition := apimeta.FindStatusCondition(build.Status.Conditions, sh.ConditionReady)
				if condition == nil {
					klog.InfoS("waiting for build", "build", build.Name)
					return ctrl.Result{}, nil
				}
				if condition.Status == metav1.ConditionFalse && condition.Reason == "Failed" {
					return r.fail(ctx, app, "BuildFailed", errors.New(condition.Message))
				}
				if condition.Status != metav1.ConditionTrue {
					return r.fail(ctx, app, "BuildInProgress", errors.New(condition.Message))
				}
				buildHash = build.Status.BuildHash
				if app.Status.BuildHash != buildHash {
					app.Status.BuildHash = buildHash
					statusChanged = true
				}
			}
			klog.InfoS("fetched artifact", "gitRepository", gitRepo.Name, "revision", art.Revision)
		}

		if snapshot.ConfigHash != app.Status.ConfigHash || driftDetected || buildHash != previousBuildHash {
			plan, err := configComponent.Plan(snapshot, buildHash)
			if err != nil {
				return ctrl.Result{}, err
			}
			workloadComponent := workload.New(r.Client, r.reader, app)
			workloadChanged, err := workloadComponent.Reconcile(ctx, plan)
			if err != nil {
				return ctrl.Result{}, err
			}
			statusChanged = statusChanged || workloadChanged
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
		readyChanged := setReady(app)
		if statusChanged || readyChanged {
			if err := r.Status().Update(ctx, app); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	setReady(app)
	app.Status.ProcessedRevision = art.Revision
	if err := r.Status().Update(ctx, app); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *ApplicationReconciler) ensureBuild(
	ctx context.Context,
	app *v1alpha1.Application,
	art artifact.Artifact,
	buildHash string,
	units []appconfig.BuildUnit,
) (*v1alpha1.Build, error) {
	build := &v1alpha1.Build{}
	build.Name = app.Name + "-build"
	build.Namespace = app.Namespace

	specUnits := make([]v1alpha1.BuildUnit, len(units))
	for i, unit := range units {
		specUnits[i] = v1alpha1.BuildUnit{
			Name:            unit.Name,
			Dockerfile:      unit.Dockerfile,
			Target:          unit.Target,
			ImageRepository: unit.ImageRepository,
			HasDockerfile:   unit.HasDockerfile,
		}
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, build, func() error {
		if build.Labels == nil {
			build.Labels = map[string]string{}
		}
		build.Labels[sh.LabelApplication] = app.Name
		build.Spec = v1alpha1.BuildSpec{
			Artifact: v1alpha1.BuildArtifact{
				URL:      art.URL,
				Digest:   art.Digest,
				Revision: art.Revision,
			},
			BuildHash: buildHash,
			Units:     specUnits,
		}
		return ctrl.SetControllerReference(app, build, r.Scheme)
	})
	if err != nil {
		return nil, err
	}
	return build, nil
}

func (r *ApplicationReconciler) deleteBuild(ctx context.Context, app *v1alpha1.Application) error {
	build := &v1alpha1.Build{}
	build.Name = app.Name + "-build"
	build.Namespace = app.Namespace

	if err := r.Get(ctx, client.ObjectKeyFromObject(build), build); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	if !metav1.IsControlledBy(build, app) {
		return fmt.Errorf("build %q is not controlled by application %q", build.Name, app.Name)
	}
	if err := r.Delete(ctx, build); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

func (r *ApplicationReconciler) loadPrivateKey(ctx context.Context, app *v1alpha1.Application) (string, error) {
	keySecret := &corev1.Secret{}
	keySecret.Name = keyring.KeySecretName(app.Name)
	keySecret.Namespace = app.Namespace

	if err := r.Get(ctx, client.ObjectKeyFromObject(keySecret), keySecret); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("get key secret: %w", err)
	}

	if !metav1.IsControlledBy(keySecret, app) {
		if err := controllerutil.SetControllerReference(app, keySecret, r.Scheme); err != nil {
			return "", fmt.Errorf("set key secret owner: %w", err)
		}
		if err := r.Update(ctx, keySecret); err != nil {
			return "", fmt.Errorf("update key secret owner: %w", err)
		}
	}

	privateKey := string(keySecret.Data[keyring.PrivateKeyData])
	if privateKey == "" {
		return "", errors.New("key secret is missing private key")
	}

	return privateKey, nil
}
