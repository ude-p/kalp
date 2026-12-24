package middleware

import (
	"net/http"
	"strings"

	authnv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/internal/keyring"
)

type Authorizer struct {
	client client.Client
}

type AccessRequest func(*http.Request) *authzv1.ResourceAttributes

func NewAuthorizer(client client.Client) *Authorizer {
	return &Authorizer{client: client}
}

func (a *Authorizer) Authorize(requestAccess AccessRequest, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, "bearer token is required", http.StatusUnauthorized)
			return
		}

		review := &authnv1.TokenReview{
			Spec: authnv1.TokenReviewSpec{Token: parts[1]},
		}
		if err := a.client.Create(r.Context(), review); err != nil {
			klog.ErrorS(err, "create token review")
			http.Error(w, "authenticate request", http.StatusInternalServerError)
			return
		}
		if !review.Status.Authenticated {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		attributes := requestAccess(r)
		if attributes == nil {
			http.Error(w, "invalid request path", http.StatusBadRequest)
			return
		}

		extra := make(map[string]authzv1.ExtraValue, len(review.Status.User.Extra))
		for key, values := range review.Status.User.Extra {
			extra[key] = authzv1.ExtraValue(values)
		}

		accessReview := &authzv1.SubjectAccessReview{
			Spec: authzv1.SubjectAccessReviewSpec{
				User:               review.Status.User.Username,
				UID:                review.Status.User.UID,
				Groups:             review.Status.User.Groups,
				Extra:              extra,
				ResourceAttributes: attributes,
			},
		}
		if err := a.client.Create(r.Context(), accessReview); err != nil {
			klog.ErrorS(err, "create subject access review")
			http.Error(w, "authorize request", http.StatusInternalServerError)
			return
		}
		if !accessReview.Status.Allowed {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func DecryptAccess(r *http.Request) *authzv1.ResourceAttributes {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	if namespace == "" || name == "" {
		return nil
	}
	return &authzv1.ResourceAttributes{
		Verb:      "get",
		Group:     "",
		Resource:  "secrets",
		Namespace: namespace,
		Name:      keyring.KeySecretName(name),
	}
}

func ApplicationEnvironmentAccess(r *http.Request) *authzv1.ResourceAttributes {
	application := strings.TrimSpace(r.PathValue("application"))
	environment := strings.TrimSpace(r.PathValue("environment"))
	if application == "" || environment == "" {
		return nil
	}
	return &authzv1.ResourceAttributes{
		Verb:      "create",
		Group:     "kalp.io",
		Resource:  "applications",
		Namespace: application + "-" + environment,
	}
}

func ReadApplicationAccess(r *http.Request) *authzv1.ResourceAttributes {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	if namespace == "" || name == "" {
		return nil
	}
	return &authzv1.ResourceAttributes{
		Verb:      "get",
		Group:     "kalp.io",
		Resource:  "applications",
		Namespace: namespace,
		Name:      name,
	}
}
