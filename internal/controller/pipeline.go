package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/build"
	"github.com/ude-p/kalp/internal/keyring"
	"github.com/ude-p/kalp/internal/manifest"
	"github.com/ude-p/kalp/internal/appconfig"
	sh "github.com/ude-p/kalp/internal/shared"
	"github.com/ude-p/kalp/internal/source"
	"github.com/ude-p/kalp/internal/workload"
)

func (r *ApplicationReconciler) reconcilePipeline(ctx context.Context, app *v1alpha1.Application) (ctrl.Result, error) {
	driftDetected := apimeta.IsStatusConditionTrue(app.Status.Conditions, sh.ConditionDriftDetected)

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
	var buildUnits []appconfig.BuildUnit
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
		if newRevision {
			if err := artifact.Validate(r.mapper, app.Namespace, snapshot.ManifestFiles); err != nil {
				return ctrl.Result{}, err
			}
			buildUnits, err = configComponent.BuildUnits()
			if err != nil {
				return r.fail(ctx, app, "InvalidBuild", err)
			}
			if err := buildComponent.Validate(snapshot, buildUnits); err != nil {
				return r.fail(ctx, app, "InvalidBuild", err)
			}
			buildNames := make([]string, len(buildUnits))
			for i, unit := range buildUnits {
				buildNames[i] = unit.Name
			}
			if !slices.Equal(app.Status.BuildNames, buildNames) {
				app.Status.BuildNames = buildNames
				statusChanged = true
			}
			klog.InfoS("fetched artifact", "gitRepository", gitRepo.Name, "revision", art.Revision)
		}

		if snapshot.ConfigHash != app.Status.ConfigHash || driftDetected {
			plan, err := configComponent.Plan(snapshot)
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
