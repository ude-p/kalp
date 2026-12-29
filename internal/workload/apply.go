package workload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sh "github.com/ude-p/kalp/internal/shared"
)

func (m *Manager) apply(ctx context.Context, object *unstructured.Unstructured) error {
	if err := m.client.Apply(
		ctx,
		client.ApplyConfigurationFromUnstructured(object),
		client.FieldOwner("kalp"),
		client.ForceOwnership,
	); err != nil {
		return fmt.Errorf("apply %s %q: %w", object.GetKind(), object.GetName(), err)
	}

	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(object.GroupVersionKind())
	if err := m.reader.Get(ctx, client.ObjectKeyFromObject(object), live); err != nil {
		return fmt.Errorf("get applied %s %q: %w", object.GetKind(), object.GetName(), err)
	}

	hash, err := Fingerprint(live)
	if err != nil {
		return err
	}
	if live.GetAnnotations()[sh.AnnotationAppliedHash] == hash {
		return nil
	}

	before := live.DeepCopy()
	annotations := live.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[sh.AnnotationAppliedHash] = hash
	live.SetAnnotations(annotations)

	if err := m.client.Patch(ctx, live, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch fingerprint on %s %q: %w", object.GetKind(), object.GetName(), err)
	}
	return nil
}

// Fingerprint returns a stable hash of the fields Kalp manages.
func Fingerprint(object *unstructured.Unstructured) (string, error) {
	normalized := object.DeepCopy().Object
	delete(normalized, "metadata")
	delete(normalized, "status")

	data, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal fingerprint object: %w", err)
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
