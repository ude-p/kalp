package secrets

import (
	"errors"
	"fmt"
	"time"

	"filippo.io/age"
	"github.com/getsops/sops/v3/aes"
	sopsage "github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores/yaml"
)

const (
	keySecretSuffix = "-kalp-keys"
	PrivateKeyData  = "private-key"
	PublicKeyData   = "public-key"
)

func KeySecretName(appName string) string {
	return appName + keySecretSuffix
}

func GenerateKeyPair() (string, string, error) {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		return "", "", fmt.Errorf("generate key pair: %w", err)
	}
	return identity.String(), identity.Recipient().String(), nil
}

func DecryptYAML(data []byte, privateKey string) ([]byte, error) {
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	tree, err := store.LoadEncryptedFile(data)
	if err != nil {
		return nil, fmt.Errorf("load encrypted file: %w", err)
	}
	if len(tree.Metadata.KeyGroups) != 1 {
		return nil, fmt.Errorf("expected one key group, got %d", len(tree.Metadata.KeyGroups))
	}

	identities := sopsage.ParsedIdentities{}
	if err := identities.Import(privateKey); err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	var dataKey []byte
	var keyErr error
	for _, masterKey := range tree.Metadata.KeyGroups[0] {
		ageKey, ok := masterKey.(*sopsage.MasterKey)
		if !ok {
			continue
		}
		identities.ApplyToMasterKey(ageKey)
		key, err := ageKey.Decrypt()
		if err != nil {
			keyErr = err
			continue
		}
		dataKey = key
		break
	}
	if dataKey == nil {
		if keyErr != nil {
			return nil, fmt.Errorf("decrypt data key: %w", keyErr)
		}
		return nil, errors.New("encrypted file has no age key")
	}

	cipher := aes.NewCipher()
	mac, err := tree.Decrypt(dataKey, cipher)
	if err != nil {
		return nil, fmt.Errorf("decrypt file: %w", err)
	}
	originalMac, err := cipher.Decrypt(
		tree.Metadata.MessageAuthenticationCode,
		dataKey,
		tree.Metadata.LastModified.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("decrypt integrity code: %w", err)
	}
	if originalMac != mac {
		return nil, errors.New("encrypted file integrity check failed")
	}

	plaintext, err := store.EmitPlainFile(tree.Branches)
	if err != nil {
		return nil, fmt.Errorf("encode plaintext file: %w", err)
	}
	return plaintext, nil
}
