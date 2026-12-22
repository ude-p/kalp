package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	"github.com/ude-p/kalp/internal/secrets"
	"github.com/ude-p/kalp/internal/shared"
)

const maxKeyRequestSize = 64 << 10

type ensureKeyRequest struct {
	Repository string `json:"repository"`
}

type ensureKeyResponse struct {
	Application string `json:"application"`
	PublicKey   string `json:"publicKey"`
}

func (s *Server) ensureApplicationKey(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")

	var request ensureKeyRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxKeyRequestSize))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "decode key request", http.StatusBadRequest)
		return
	}

	appName, err := applicationName(request.Repository)
	if err != nil {
		http.Error(w, "invalid repository URL", http.StatusBadRequest)
		return
	}

	publicKey, err := s.ensureApplicationKeySecret(r.Context(), namespace, appName)
	if err != nil {
		klog.ErrorS(err, "ensure application key", "namespace", namespace, "application", appName)
		http.Error(w, "ensure application key", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(ensureKeyResponse{
		Application: appName,
		PublicKey:   publicKey,
	}); err != nil {
		klog.ErrorS(err, "write key response", "namespace", namespace, "application", appName)
	}
}

func (s *Server) ensureApplicationKeySecret(ctx context.Context, namespace, appName string) (string, error) {
	key := types.NamespacedName{
		Namespace: namespace,
		Name:      secrets.KeySecretName(appName),
	}

	keySecret := &corev1.Secret{}
	if err := s.Reader.Get(ctx, key, keySecret); err == nil {
		return publicKeyFromSecret(keySecret)
	} else if !apierrors.IsNotFound(err) {
		return "", fmt.Errorf("get key secret: %w", err)
	}

	privateKey, publicKey, err := secrets.GenerateKeyPair()
	if err != nil {
		return "", err
	}
	keySecret = &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace},
		Type:       corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			secrets.PrivateKeyData: []byte(privateKey),
			secrets.PublicKeyData:  []byte(publicKey),
		},
	}
	if err := s.Client.Create(ctx, keySecret); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return "", fmt.Errorf("create key secret: %w", err)
		}
		if err := s.Reader.Get(ctx, key, keySecret); err != nil {
			return "", fmt.Errorf("get existing key secret: %w", err)
		}
		return publicKeyFromSecret(keySecret)
	}

	return publicKey, nil
}

func publicKeyFromSecret(secret *corev1.Secret) (string, error) {
	publicKey := string(secret.Data[secrets.PublicKeyData])
	if publicKey == "" {
		return "", errors.New("key secret is missing public key")
	}
	return publicKey, nil
}

func applicationName(rawURL string) (string, error) {
	normalized, err := shared.NormalizeRepository(rawURL)
	if err != nil {
		return "", err
	}

	parsed, err := url.Parse(normalized)
	if err != nil {
		return "", fmt.Errorf("parse repository URL %q: %w", rawURL, err)
	}

	base := parsed.Path
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}

	var slug strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(base) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slug.WriteRune(r)
			lastHyphen = false
			continue
		}
		if slug.Len() > 0 && !lastHyphen {
			slug.WriteByte('-')
			lastHyphen = true
		}
	}

	name := strings.Trim(slug.String(), "-")
	if name == "" {
		name = "app"
	}
	if len(name) > 54 {
		name = strings.TrimRight(name[:54], "-")
	}

	sum := sha256.Sum256([]byte(normalized))
	return name + "-" + hex.EncodeToString(sum[:])[:8], nil
}
