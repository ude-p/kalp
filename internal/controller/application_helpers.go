package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/keyring"
)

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
