package source

import (
	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"

	"github.com/ude-p/kalp/internal/artifact"
)

func readyArtifact(gitRepo *sourcev1.GitRepository) (artifact.Artifact, bool) {
	if gitRepo.Status.ObservedGeneration != gitRepo.Generation || gitRepo.Status.Artifact == nil {
		return artifact.Artifact{}, false
	}
	if !apimeta.IsStatusConditionTrue(gitRepo.Status.Conditions, meta.ReadyCondition) {
		return artifact.Artifact{}, false
	}
	return artifact.Artifact{
		URL:      gitRepo.Status.Artifact.URL,
		Digest:   gitRepo.Status.Artifact.Digest,
		Revision: gitRepo.Status.Artifact.Revision,
	}, true
}
