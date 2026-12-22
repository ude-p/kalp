package api

import (
	"net/http"
	"strings"

	authnv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	"k8s.io/klog/v2"

	"github.com/ude-p/kalp/internal/secrets"
)

func (s *Server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, "bearer token is required", http.StatusUnauthorized)
			return
		}

		review := &authnv1.TokenReview{
			Spec: authnv1.TokenReviewSpec{Token: parts[1]},
		}
		if err := s.Client.Create(r.Context(), review); err != nil {
			klog.ErrorS(err, "create token review")
			http.Error(w, "authenticate request", http.StatusInternalServerError)
			return
		}
		if !review.Status.Authenticated {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		namespace := r.PathValue("namespace")
		name := r.PathValue("name")
		if namespace == "" || name == "" {
			http.Error(w, "namespace and application name are required", http.StatusBadRequest)
			return
		}

		extra := make(map[string]authzv1.ExtraValue, len(review.Status.User.Extra))
		for key, values := range review.Status.User.Extra {
			extra[key] = authzv1.ExtraValue(values)
		}

		access := &authzv1.SubjectAccessReview{
			Spec: authzv1.SubjectAccessReviewSpec{
				User:   review.Status.User.Username,
				UID:    review.Status.User.UID,
				Groups: review.Status.User.Groups,
				Extra:  extra,
				ResourceAttributes: &authzv1.ResourceAttributes{
					Verb:      "get",
					Group:     "",
					Resource:  "secrets",
					Namespace: namespace,
					Name:      secrets.KeySecretName(name),
				},
			},
		}
		if err := s.Client.Create(r.Context(), access); err != nil {
			klog.ErrorS(err, "create subject access review", "namespace", namespace, "application", name)
			http.Error(w, "authorize request", http.StatusInternalServerError)
			return
		}
		if !access.Status.Allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}
