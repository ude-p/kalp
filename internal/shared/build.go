package shared

import (
	"crypto/sha256"
	"encoding/hex"
)

func BuildID(buildHash string) string {
	if len(buildHash) > 16 {
		return buildHash[:16]
	}
	return buildHash
}

func WorkloadJobName(appName, workloadName, configVersion, buildID string) string {
	seed := appName + "\n" + workloadName + "\n" + configVersion
	if buildID != "" {
		seed += "\n" + buildID
	}
	sum := sha256.Sum256([]byte(seed))
	return "kalp-job-" + hex.EncodeToString(sum[:])[:16]
}
