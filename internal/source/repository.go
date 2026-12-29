// Package source manages the Flux GitRepository for an Application and reports
// when its artifact is ready.
package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	sh "github.com/ude-p/kalp/internal/shared"
)

type Error struct {
	Reason string
	Err    error
}

func (e *Error) Error() string {
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

type Manager struct {
	client client.Client
	scheme *runtime.Scheme
}

type Result struct {
	Repository *sourcev1.GitRepository
	Artifact   artifact.Artifact
	Ready      bool
}

func New(c client.Client, scheme *runtime.Scheme) *Manager {
	return &Manager{
		client: c,
		scheme: scheme,
	}
}

func (m *Manager) Reconcile(ctx context.Context, app *v1alpha1.Application) (Result, error) {
	name, err := repositoryName(app.Spec.Repository.URL, app.Spec.Repository.Branch)
	if err != nil {
		return Result{}, &Error{Reason: "InvalidRepositoryURL", Err: err}
	}

	gitRepo := &sourcev1.GitRepository{}
	gitRepo.Name = name
	gitRepo.Namespace = app.Namespace
	if _, err := controllerutil.CreateOrUpdate(ctx, m.client, gitRepo, func() error {
		gitRepo.Spec.URL = app.Spec.Repository.URL
		gitRepo.Spec.Reference = &sourcev1.GitRepositoryRef{Branch: app.Spec.Repository.Branch}
		gitRepo.Spec.Interval = metav1.Duration{Duration: sh.FluxReconcileInterval}
		if app.Spec.Repository.SecretRef != "" {
			gitRepo.Spec.SecretRef = &meta.LocalObjectReference{Name: app.Spec.Repository.SecretRef}
		} else {
			gitRepo.Spec.SecretRef = nil
		}
		return ctrl.SetControllerReference(app, gitRepo, m.scheme)
	}); err != nil {
		var owned *controllerutil.AlreadyOwnedError
		if apierrors.IsAlreadyExists(err) || errors.As(err, &owned) {
			return Result{}, &Error{Reason: "DuplicateRepository", Err: err}
		}
		return Result{}, err
	}

	art, ready := readyArtifact(gitRepo)
	return Result{
		Repository: gitRepo,
		Artifact:   art,
		Ready:      ready,
	}, nil
}

// repositoryName derives the GitRepository name from a repository URL and
// branch, so that the same repository always maps to the same object.
func repositoryName(rawURL, branch string) (string, error) {
	value := strings.TrimSpace(rawURL)

	if rest, ok := strings.CutPrefix(value, "git@"); ok {
		host, path, ok := strings.Cut(rest, ":")
		if !ok {
			return "", fmt.Errorf("invalid repository URL %q", rawURL)
		}
		value = "https://" + host + "/" + path
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		parsed, err = url.Parse("https://" + value)
	}
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid repository URL %q", rawURL)
	}

	host := strings.ToLower(parsed.Host)
	path := strings.TrimSuffix(strings.TrimSuffix(parsed.Path, "/"), ".git")
	if host == "github.com" || host == "gitlab.com" || host == "bitbucket.org" {
		path = strings.ToLower(path)
	}

	normalized := "https://" + host + path
	sum := sha256.Sum256([]byte(normalized + "\n" + strings.TrimSpace(branch)))
	return "kalp-" + hex.EncodeToString(sum[:])[:10], nil
}
