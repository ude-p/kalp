package build

import (
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/appconfig"
)

type Manager struct {
	client client.Client
	scheme *runtime.Scheme
	app    *v1alpha1.Application
}

func New(
	c client.Client,
	scheme *runtime.Scheme,
	app *v1alpha1.Application,
) *Manager {
	return &Manager{
		client: c,
		scheme: scheme,
		app:    app,
	}
}

func (b *Manager) Validate(
	snapshot artifact.Snapshot,
	units []appconfig.BuildUnit,
) error {
	if snapshot.BuildHash == b.app.Status.BuildHash {
		return nil
	}
	if snapshot.BuildHash == "" {
		return errors.New("build hash is required")
	}
	if len(units) == 0 {
		return nil
	}
	if b.app.Spec.Registry == "" {
		return errors.New("application registry is required for builds")
	}
	for _, unit := range units {
		if _, ok := snapshot.Files[unit.Dockerfile]; ok {
			continue
		}
		if unit.Dockerfile != "Dockerfile" {
			return fmt.Errorf("build %q: dockerfile %q not found", unit.Name, unit.Dockerfile)
		}
		if unit.Target != "" {
			return fmt.Errorf("build %q: dockerfile %q not found for target %q", unit.Name, unit.Dockerfile, unit.Target)
		}
	}
	return nil
}

