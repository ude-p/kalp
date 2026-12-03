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
	Repositories []Repository `json:"repositories"`
	Registry     string       `json:"registry"`
}

type ApplicationStatus struct {
	ReadyReplicas      int32             `json:"readyReplicas,omitempty"`
	ProcessedRevisions map[string]string `json:"processedRevisions,omitempty"`
}

type Repository struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Branch string `json:"branch"`
}
