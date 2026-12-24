package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/klog/v2"

	sh "github.com/ude-p/kalp/internal/shared"
)

type ensureNamespaceResponse struct {
	Namespace string `json:"namespace"`
}

func (h *Handler) InitNamespace(w http.ResponseWriter, r *http.Request) {
	application := strings.TrimSpace(r.PathValue("application"))
	environment := strings.TrimSpace(r.PathValue("environment"))
	namespace, err := applicationNamespace(application, environment)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ns := &corev1.Namespace{}
	err = h.reader.Get(r.Context(), types.NamespacedName{Name: namespace}, ns)
	switch {
	case err == nil:
		if !namespaceMatches(ns, application, environment) {
			http.Error(w, "namespace already exists with different labels", http.StatusConflict)
			return
		}
		writeNamespaceResponse(w, http.StatusOK, namespace)
		return
	case !apierrors.IsNotFound(err):
		klog.ErrorS(err, "get namespace", "namespace", namespace)
		http.Error(w, "get namespace", http.StatusInternalServerError)
		return
	}

	ns = &corev1.Namespace{
		Name: namespace,
		Labels: map[string]string{
			sh.LabelApplication: application,
			sh.LabelEnvironment: environment,
		},
	}
	if err := h.client.Create(r.Context(), ns); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			klog.ErrorS(err, "create namespace", "namespace", namespace)
			http.Error(w, "create namespace", http.StatusInternalServerError)
			return
		}
		if err := h.reader.Get(r.Context(), types.NamespacedName{Name: namespace}, ns); err != nil {
			klog.ErrorS(err, "get namespace after conflict", "namespace", namespace)
			http.Error(w, "get namespace", http.StatusInternalServerError)
			return
		}
		if !namespaceMatches(ns, application, environment) {
			http.Error(w, "namespace already exists with different labels", http.StatusConflict)
			return
		}
		writeNamespaceResponse(w, http.StatusOK, namespace)
		return
	}

	writeNamespaceResponse(w, http.StatusCreated, namespace)
}

func applicationNamespace(application, environment string) (string, error) {
	namespace := application + "-" + environment
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return "", fmt.Errorf("invalid namespace %q: %s", namespace, strings.Join(problems, "; "))
	}
	return namespace, nil
}

func namespaceMatches(namespace *corev1.Namespace, application, environment string) bool {
	return namespace.Labels[sh.LabelApplication] == application &&
		namespace.Labels[sh.LabelEnvironment] == environment
}

func writeNamespaceResponse(w http.ResponseWriter, status int, namespace string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(ensureNamespaceResponse{Namespace: namespace}); err != nil {
		klog.ErrorS(err, "write namespace response", "namespace", namespace)
	}
}
