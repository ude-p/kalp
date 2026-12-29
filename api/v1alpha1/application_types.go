// +kubebuilder:object:generate=true
// +groupName=kalp.io
package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
type ApplicationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Application `json:"items"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
type Application struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ApplicationSpec   `json:"spec,omitempty"`
	Status ApplicationStatus `json:"status,omitempty"`
}

type ApplicationSpec struct {
	Repository  Repository `json:"repository"`
	Registry    string     `json:"registry"`
	Environment string     `json:"environment,omitempty"`
}

type ApplicationStatus struct {
	ReadyReplicas     int32    `json:"readyReplicas,omitempty"`
	ProcessedRevision string   `json:"processedRevision,omitempty"`
	ConfigHash        string   `json:"configHash,omitempty"`
	BuildHash         string   `json:"buildHash,omitempty"`
	BuildNames        []string `json:"buildNames,omitempty"`
	HasManifests      bool     `json:"hasManifests,omitempty"`

	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type Repository struct {
	URL       string `json:"url"`
	Branch    string `json:"branch"`
	SecretRef string `json:"secretRef,omitempty"`
}
