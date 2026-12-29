package shared

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const defaultBuildName = "default"

func BuildID(buildHash string) string {
	if len(buildHash) > 16 {
		return buildHash[:16]
	}
	return buildHash
}

func BuildName(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return defaultBuildName
	}
	return target
}

func BuildImageRepository(registry, appName, buildName string) string {
	registry = strings.TrimRight(registry, "/")
	buildName = BuildName(buildName)
	if buildName == defaultBuildName {
		return registry + "/" + appName
	}
	return registry + "/" + appName + "-" + buildName
}

func WorkloadJobName(appName, workloadName, configVersion, buildID string) string {
	seed := appName + "\n" + workloadName + "\n" + configVersion
	if buildID != "" {
		seed += "\n" + buildID
	}
	sum := sha256.Sum256([]byte(seed))
	return "kalp-job-" + hex.EncodeToString(sum[:])[:16]
}
