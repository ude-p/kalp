package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
)

type ensureKeyResponse struct {
	Application string `json:"application"`
	Namespace   string `json:"namespace"`
	PublicKey   string `json:"publicKey"`
}

func (h *Handler) EnsureKey(w http.ResponseWriter, r *http.Request) {
	application := strings.TrimSpace(r.PathValue("application"))
	environment := strings.TrimSpace(r.PathValue("environment"))
	namespace, err := applicationNamespace(application, environment)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ns := &corev1.Namespace{}
	if err := h.reader.Get(r.Context(), types.NamespacedName{Name: namespace}, ns); err != nil {
		if apierrors.IsNotFound(err) {
			http.Error(w, "application namespace not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get application namespace", "namespace", namespace)
		http.Error(w, "get application namespace", http.StatusInternalServerError)
		return
	}
	if !namespaceMatches(ns, application, environment) {
		http.Error(w, "application namespace does not match application and environment", http.StatusConflict)
		return
	}

	publicKey, err := h.keyring.Ensure(r.Context(), namespace, application)
	if err != nil {
		klog.ErrorS(err, "ensure application key", "namespace", namespace, "application", application)
		http.Error(w, "ensure application key", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(ensureKeyResponse{
		Application: application,
		Namespace:   namespace,
		PublicKey:   publicKey,
	}); err != nil {
		klog.ErrorS(err, "write key response", "namespace", namespace, "application", application)
	}
}
