// Package applicationkey reconciles ApplicationKey resources.
package applicationkey

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/keyring"
	sh "github.com/ude-p/kalp/internal/shared"
)

var (
	errNamespaceConflict = errors.New("namespace exists with different Kalp labels")
	errInvalidKeySecret  = errors.New("key secret is invalid")
)

type Reconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	key := &v1alpha1.ApplicationKey{}
	if err := r.Get(ctx, req.NamespacedName, key); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	namespace, err := applicationNamespace(key)
	if err != nil {
		return r.setStatus(ctx, key, "", "", "", "InvalidSpec", err.Error(), false)
	}
	secretName := keyring.KeySecretName(key.Spec.Application)

	if err := r.ensureNamespace(ctx, key, namespace); err != nil {
		if errors.Is(err, errNamespaceConflict) {
			return r.setStatus(ctx, key, namespace, secretName, "", "NamespaceConflict", err.Error(), false)
		}
		return ctrl.Result{}, err
	}

	publicKey, err := r.ensureKeySecret(ctx, namespace, key.Spec.Application, secretName)
	if err != nil {
		if errors.Is(err, errInvalidKeySecret) {
			return r.setStatus(ctx, key, namespace, secretName, "", "InvalidKeySecret", err.Error(), false)
		}
		if _, statusErr := r.setStatus(ctx, key, namespace, secretName, "", "KeyError", err.Error(), false); statusErr != nil {
			return ctrl.Result{}, statusErr
		}
		return ctrl.Result{}, err
	}

	return r.setStatus(ctx, key, namespace, secretName, publicKey, "Ready", "Application key is ready", true)
}

func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.ApplicationKey{}).
		Complete(r)
}

func applicationNamespace(key *v1alpha1.ApplicationKey) (string, error) {
	application := strings.TrimSpace(key.Spec.Application)
	environment := strings.TrimSpace(key.Spec.Environment)
	if application == "" || environment == "" {
		return "", errors.New("application and environment are required")
	}

	namespace := application + "-" + environment
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return "", fmt.Errorf("invalid namespace %q: %s", namespace, strings.Join(problems, "; "))
	}
	if problems := validation.IsDNS1123Subdomain(keyring.KeySecretName(application)); len(problems) > 0 {
		return "", fmt.Errorf("invalid secret name %q: %s", keyring.KeySecretName(application), strings.Join(problems, "; "))
	}
	return namespace, nil
}

func (r *Reconciler) ensureNamespace(ctx context.Context, key *v1alpha1.ApplicationKey, name string) error {
	namespace := &corev1.Namespace{}
	err := r.Get(ctx, client.ObjectKey{Name: name}, namespace)
	if apierrors.IsNotFound(err) {
		namespace = &corev1.Namespace{
			Name: name,
			Labels: map[string]string{
				sh.LabelApplication: key.Spec.Application,
				sh.LabelEnvironment: key.Spec.Environment,
			},
		}
		if err := r.Create(ctx, namespace); err != nil {
			return fmt.Errorf("create namespace %q: %w", name, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("get namespace %q: %w", name, err)
	}
	if namespace.Labels[sh.LabelApplication] != key.Spec.Application ||
		namespace.Labels[sh.LabelEnvironment] != key.Spec.Environment {
		return errNamespaceConflict
	}
	return nil
}

func (r *Reconciler) ensureKeySecret(ctx context.Context, namespace, application, secretName string) (string, error) {
	secret := &corev1.Secret{}
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: secretName}, secret)
	switch {
	case err == nil:
		privateKey := string(secret.Data[keyring.PrivateKeyData])
		publicKey := string(secret.Data[keyring.PublicKeyData])
		if privateKey == "" || publicKey == "" {
			return "", fmt.Errorf("%w: secret %s/%s is missing key data", errInvalidKeySecret, namespace, secretName)
		}
		return publicKey, nil
	case !apierrors.IsNotFound(err):
		return "", fmt.Errorf("get key secret %s/%s: %w", namespace, secretName, err)
	}

	store := keyring.NewStore(r.Client, r.Client)
	publicKey, err := store.Ensure(ctx, namespace, application)
	if err != nil {
		return "", err
	}
	return publicKey, nil
}

func (r *Reconciler) setStatus(ctx context.Context, key *v1alpha1.ApplicationKey, namespace, secretName, publicKey, reason, message string, ready bool) (ctrl.Result, error) {
	before := key.Status.DeepCopy()
	key.Status.Namespace = namespace
	key.Status.SecretName = secretName
	key.Status.PublicKey = publicKey

	status := metav1.ConditionFalse
	if ready {
		status = metav1.ConditionTrue
	}
	apimeta.SetStatusCondition(&key.Status.Conditions, metav1.Condition{
		Type:               sh.ConditionReady,
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: key.Generation,
	})

	if reflect.DeepEqual(*before, key.Status) {
		return ctrl.Result{}, nil
	}
	if err := r.Status().Update(ctx, key); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}
