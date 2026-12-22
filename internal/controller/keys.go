package controller

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/secrets"
)

func (r *ApplicationReconciler) ensureKeyPair(ctx context.Context, app *v1alpha1.Application) (string, error) {
	secret := &corev1.Secret{}
	secret.Name = secrets.KeySecretName(app.Name)
	secret.Namespace = app.Namespace

	var publicKey string
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, secret, func() error {
		if err := controllerutil.SetControllerReference(app, secret, r.Scheme); err != nil {
			return err
		}
		if len(secret.Data) > 0 {
			publicKey = string(secret.Data[secrets.PublicKeyData])
			if publicKey == "" {
				return errors.New("key secret is missing public key")
			}
			return nil
		}

		privateKey, generatedPublicKey, err := secrets.GenerateKeyPair()
		if err != nil {
			return err
		}
		publicKey = generatedPublicKey
		secret.Type = corev1.SecretTypeOpaque
		secret.Data = map[string][]byte{
			secrets.PrivateKeyData: []byte(privateKey),
			secrets.PublicKeyData:  []byte(publicKey),
		}
		return nil
	}); err != nil {
		return "", fmt.Errorf("ensure key secret: %w", err)
	}

	return publicKey, nil
}
