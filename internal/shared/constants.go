package shared

import "time"

const (
	LabelApplication = "kalp.io/application"
	LabelEnvironment = "kalp.io/environment"
	LabelWorkload    = "kalp.io/workload"
	LabelManagedBy   = "kalp.io/managed-by"
	LabelConfigHash  = "kalp.io/config-hash"
	LabelBuildImage  = "kalp.io/build-image"
	LabelBuildName   = "kalp.io/build-name"
	LabelComponent   = "kalp.io/component"
	LabelBuildID     = "kalp.io/build-id"

	AnnotationBuildHash   = "kalp.io/build-hash"
	AnnotationAppliedHash = "kalp.io/applied-hash"

	ManagedByConfig   = "config"
	ComponentWorkload = "workload"
	ComponentBuild    = "build"

	ConditionReady         = "Ready"
	ConditionDriftDetected = "DriftDetected"

	// FluxReconcileInterval is the reconcile interval for Flux objects owned by an Application.
	FluxReconcileInterval = time.Minute
)
