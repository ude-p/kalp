package handlers

import (
	"errors"
	"io"
	"net/http"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/keyring"
)

const maxSecretFileSize = 1 << 20

func (h *Handler) DecryptSecrets(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSecretFileSize))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "encrypted secret file is too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "read encrypted secret file", http.StatusBadRequest)
		return
	}
	if len(body) == 0 {
		http.Error(w, "encrypted secret file is empty", http.StatusBadRequest)
		return
	}

	app := &v1alpha1.Application{}
	if err := h.reader.Get(r.Context(), types.NamespacedName{Namespace: namespace, Name: name}, app); err != nil {
		if apierrors.IsNotFound(err) {
			http.Error(w, "application not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get application", "namespace", namespace, "application", name)
		http.Error(w, "get application", http.StatusInternalServerError)
		return
	}

	privateKey, err := h.keyring.PrivateKey(r.Context(), namespace, name)
	if err != nil {
		if errors.Is(err, keyring.ErrKeySecretNotFound) {
			http.Error(w, "application key secret not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get key secret", "namespace", namespace, "application", name)
		http.Error(w, "get key secret", http.StatusInternalServerError)
		return
	}

	plaintext, err := keyring.DecryptYAML(body, privateKey)
	if err != nil {
		klog.ErrorS(err, "decrypt secret file", "namespace", namespace, "application", name)
		http.Error(w, "decrypt secret file", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(plaintext); err != nil {
		klog.ErrorS(err, "write decrypted secret file", "namespace", namespace, "application", name)
	}
}
