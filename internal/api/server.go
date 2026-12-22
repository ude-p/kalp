package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/secrets"
)

const (
	listenAddr        = ":8090"
	maxSecretFileSize = 1 << 20
	shutdownTimeout   = 5 * time.Second
)

type Server struct {
	Client client.Client
	Reader client.Reader
}

func (*Server) NeedLeaderElection() bool {
	return false
}

func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.Handle("POST /v1/namespaces/{namespace}/applications/{name}/secrets/decrypt", s.authorize(decryptAccess, http.HandlerFunc(s.decryptSecrets)))
	mux.Handle("POST /v1/namespaces/{namespace}/application-keys", s.authorize(createApplicationAccess, http.HandlerFunc(s.ensureApplicationKey)))

	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", listenAddr, err)
	}

	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		err := httpServer.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown API server: %w", err)
		}
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) decryptSecrets(w http.ResponseWriter, r *http.Request) {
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
	if err := s.Reader.Get(r.Context(), types.NamespacedName{Namespace: namespace, Name: name}, app); err != nil {
		if apierrors.IsNotFound(err) {
			http.Error(w, "application not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get application", "namespace", namespace, "application", name)
		http.Error(w, "get application", http.StatusInternalServerError)
		return
	}

	keySecret := &corev1.Secret{}
	keySecret.Name = secrets.KeySecretName(name)
	keySecret.Namespace = namespace
	if err := s.Reader.Get(r.Context(), client.ObjectKeyFromObject(keySecret), keySecret); err != nil {
		if apierrors.IsNotFound(err) {
			http.Error(w, "application key secret not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get key secret", "namespace", namespace, "application", name)
		http.Error(w, "get key secret", http.StatusInternalServerError)
		return
	}

	privateKey := keySecret.Data[secrets.PrivateKeyData]
	if len(privateKey) == 0 {
		http.Error(w, "application key secret is invalid", http.StatusInternalServerError)
		return
	}

	plaintext, err := secrets.DecryptYAML(body, string(privateKey))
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
