package keyring

import (
	"context"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	keySecretSuffix = "-kalp-keys"
	PrivateKeyData  = "private-key"
	PublicKeyData   = "public-key"
)

var ErrKeySecretNotFound = errors.New("application key secret not found")

func KeySecretName(appName string) string {
	return appName + keySecretSuffix
}

type Store struct {
	client client.Client
	reader client.Reader
}

func NewStore(client client.Client, reader client.Reader) *Store {
	return &Store{client: client, reader: reader}
}

func (s *Store) Ensure(ctx context.Context, namespace, appName string) (string, error) {
	key := types.NamespacedName{
		Namespace: namespace,
		Name:      KeySecretName(appName),
	}

	keySecret := &corev1.Secret{}
	switch err := s.reader.Get(ctx, key, keySecret); {
	case err == nil:
		return publicKeyFromSecret(keySecret)
	case !apierrors.IsNotFound(err):
		return "", fmt.Errorf("get key secret: %w", err)
	}

	privateKey, publicKey, err := GenerateKeyPair()
	if err != nil {
		return "", err
	}
	keySecret = &corev1.Secret{
		Name:      key.Name,
		Namespace: key.Namespace,
		Type:      corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			PrivateKeyData: []byte(privateKey),
			PublicKeyData:  []byte(publicKey),
		},
	}
	if err := s.client.Create(ctx, keySecret); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return "", fmt.Errorf("create key secret: %w", err)
		}
		if err := s.reader.Get(ctx, key, keySecret); err != nil {
			return "", fmt.Errorf("get existing key secret: %w", err)
		}
		return publicKeyFromSecret(keySecret)
	}

	return publicKey, nil
}

func (s *Store) PrivateKey(ctx context.Context, namespace, appName string) (string, error) {
	keySecret := &corev1.Secret{}
	keySecret.Name = KeySecretName(appName)
	keySecret.Namespace = namespace

	if err := s.reader.Get(ctx, client.ObjectKeyFromObject(keySecret), keySecret); err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf("%w: %w", ErrKeySecretNotFound, err)
		}
		return "", fmt.Errorf("get key secret: %w", err)
	}

	privateKey := string(keySecret.Data[PrivateKeyData])
	if privateKey == "" {
		return "", errors.New("key secret is missing private key")
	}
	return privateKey, nil
}

func publicKeyFromSecret(secret *corev1.Secret) (string, error) {
	publicKey := string(secret.Data[PublicKeyData])
	if publicKey == "" {
		return "", errors.New("key secret is missing public key")
	}
	return publicKey, nil
}
