package artifact

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
)

// Validate checks that raw manifest files decode to namespaced Kubernetes
// objects in the Application namespace.
func Validate(mapper apimeta.RESTMapper, namespace string, files map[string][]byte) error {
	if len(files) == 0 {
		return nil
	}
	if mapper == nil {
		return errors.New("REST mapper is required to validate manifests")
	}

	var errs []error
	for _, name := range slices.Sorted(maps.Keys(files)) {
		decoder := k8syaml.NewYAMLOrJSONDecoder(bytes.NewReader(files[name]), 4096)
		for {
			object := &unstructured.Unstructured{}
			err := decoder.Decode(object)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("decode manifests/%s: %w", name, err))
				break
			}
			if len(object.Object) == 0 {
				continue
			}

			objectNamespace, _, err := unstructured.NestedString(object.Object, "metadata", "namespace")
			if err != nil {
				errs = append(errs, fmt.Errorf("manifests/%s: metadata.namespace is not a string", name))
				continue
			}
			if objectNamespace != "" && objectNamespace != namespace {
				errs = append(errs, fmt.Errorf("manifests/%s: namespace %q does not match %q", name, objectNamespace, namespace))
			}

			gvk := object.GroupVersionKind()
			mapping, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
			if err != nil {
				errs = append(errs, fmt.Errorf("manifests/%s: resolve %s: %w", name, gvk, err))
				continue
			}
			if mapping.Scope.Name() != apimeta.RESTScopeNameNamespace {
				errs = append(errs, fmt.Errorf("manifests/%s: %s %q is cluster-scoped", name, object.GetKind(), object.GetName()))
			}
		}
	}

	return errors.Join(errs...)
}
