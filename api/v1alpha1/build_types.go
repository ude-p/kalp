// +kubebuilder:object:generate=true
// +groupName=kalp.io
package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
type BuildList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Build `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
type Build struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BuildSpec   `json:"spec,omitempty"`
	Status BuildStatus `json:"status,omitempty"`
}

type BuildSpec struct {
	Artifact  BuildArtifact `json:"artifact"`
	BuildHash string        `json:"buildHash"`
	Units     []BuildUnit   `json:"units,omitempty"`
}

type BuildArtifact struct {
	URL      string `json:"url"`
	Digest   string `json:"digest"`
	Revision string `json:"revision,omitempty"`
}

type BuildUnit struct {
	Name            string `json:"name"`
	Dockerfile      string `json:"dockerfile,omitempty"`
	Target          string `json:"target,omitempty"`
	ImageRepository string `json:"imageRepository"`
	HasDockerfile   bool   `json:"hasDockerfile,omitempty"`
}

type BuildStatus struct {
	ObservedGeneration int64             `json:"observedGeneration,omitempty"`
	BuildHash          string            `json:"buildHash,omitempty"`
	Images             map[string]string `json:"images,omitempty"`

	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}
