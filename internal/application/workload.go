package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/keyring"
	sh "github.com/ude-p/kalp/internal/shared"
)

type Workload struct {
	client client.Client
	reader client.Reader
	scheme *runtime.Scheme
	app    *v1alpha1.Application
	bundle *Bundle
}

type Error struct {
	Reason string
	Err    error
}

func (e *Error) Error() string {
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

func New(
	c client.Client,
	reader client.Reader,
	scheme *runtime.Scheme,
	app *v1alpha1.Application,
) *Workload {
	return &Workload{
		client: c,
		reader: reader,
		scheme: scheme,
		app:    app,
	}
}

func (w *Workload) Validate(snapshot artifact.Snapshot, privateKey string) error {
	configFiles := maps.Clone(snapshot.ConfigFiles)
	if encrypted, ok := configFiles[SecretsFile]; ok {
		if privateKey == "" {
			return &Error{
				Reason: "MissingKey",
				Err:    errors.New("application key secret not found"),
			}
		}
		plaintext, err := keyring.DecryptYAML(encrypted, privateKey)
		if err != nil {
			return &Error{
				Reason: "InvalidSecrets",
				Err:    err,
			}
		}
		configFiles[SecretsFile] = plaintext
	}

	bundle := &Bundle{}
	if err := bundle.Load(configFiles); err != nil {
		return &Error{
			Reason: "InvalidConfiguration",
			Err:    err,
		}
	}
	if err := bundle.Validate(); err != nil {
		return &Error{
			Reason: "InvalidConfiguration",
			Err:    err,
		}
	}
	w.bundle = bundle
	return nil
}

func (w *Workload) Reconcile(
	ctx context.Context,
	snapshot artifact.Snapshot,
	force bool,
) (bool, error) {
	if snapshot.ConfigHash == w.app.Status.ConfigHash && !force {
		return false, nil
	}
	if w.bundle == nil {
		return false, errors.New("config is not validated")
	}

	configBuildHash := snapshot.BuildHash
	if w.app.Status.BuildHash != "" {
		configBuildHash = w.app.Status.BuildHash
	}
	input := applyInput{
		app:        w.app,
		model:      w.bundle.Resolve(w.app.Spec.Environment),
		secrets:    w.bundle.Secrets,
		buildHash:  configBuildHash,
		configHash: snapshot.ConfigHash,
	}

	configVersion := input.configHash
	if len(configVersion) > 16 {
		configVersion = configVersion[:16]
	}
	desired, err := w.renderDesired(input, configVersion)
	if err != nil {
		return false, err
	}

	for _, object := range desired {
		if err := w.client.Apply(
			ctx,
			client.ApplyConfigurationFromUnstructured(object),
			client.FieldOwner("kalp"),
			client.ForceOwnership,
		); err != nil {
			return false, fmt.Errorf("apply %s %q: %w", object.GetKind(), object.GetName(), err)
		}

		live := &unstructured.Unstructured{}
		live.SetGroupVersionKind(object.GroupVersionKind())
		if err := w.reader.Get(ctx, client.ObjectKeyFromObject(object), live); err != nil {
			return false, fmt.Errorf("get applied %s %q: %w", object.GetKind(), object.GetName(), err)
		}

		hash, err := Fingerprint(live)
		if err != nil {
			return false, err
		}
		if live.GetAnnotations()[sh.AnnotationAppliedHash] == hash {
			continue
		}

		before := live.DeepCopy()
		annotations := live.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[sh.AnnotationAppliedHash] = hash
		live.SetAnnotations(annotations)

		if err := w.client.Patch(ctx, live, client.MergeFrom(before)); err != nil {
			return false, fmt.Errorf("patch fingerprint on %s %q: %w", object.GetKind(), object.GetName(), err)
		}
	}

	if err := w.pruneConfig(ctx, w.app, configVersion); err != nil {
		return false, err
	}

	w.app.Status.ConfigHash = snapshot.ConfigHash
	apimeta.RemoveStatusCondition(&w.app.Status.Conditions, sh.ConditionDriftDetected)

	return true, nil
}

func (w *Workload) BuildUnits() ([]BuildUnit, error) {
	if w.bundle == nil {
		return nil, errors.New("application is not validated")
	}
	return w.bundle.Resolve(w.app.Spec.Environment).BuildUnits(
		w.app.Name,
		w.app.Spec.Registry,
	)
}

type applyInput struct {
	app        *v1alpha1.Application
	model      *App
	secrets    SecretGroups
	buildHash  string
	configHash string
}

func (w *Workload) renderDesired(input applyInput, configVersion string) ([]*unstructured.Unstructured, error) {
	var objects []client.Object

	if err := w.renderConfigMaps(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderSecrets(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderPVCs(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderDeployments(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderStatefulSets(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderJobs(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderServices(input, configVersion, &objects); err != nil {
		return nil, err
	}
	if err := w.renderIngresses(input, configVersion, &objects); err != nil {
		return nil, err
	}

	desired := make([]*unstructured.Unstructured, 0, len(objects))
	for _, object := range objects {
		unstructuredObject, err := w.toUnstructured(object)
		if err != nil {
			return nil, err
		}
		desired = append(desired, unstructuredObject)
	}
	return desired, nil
}

// Fingerprint returns a stable hash of the fields Kalp manages.
func Fingerprint(object *unstructured.Unstructured) (string, error) {
	normalized := object.DeepCopy().Object
	delete(normalized, "metadata")
	delete(normalized, "status")

	data, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("marshal fingerprint object: %w", err)
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (w *Workload) renderConfigMaps(input applyInput, configVersion string, objects *[]client.Object) error {
	prefix := input.app.Name + "-"
	for _, name := range slices.Sorted(maps.Keys(input.model.Config)) {
		configMap := &corev1.ConfigMap{
			Name:      prefix + name,
			Namespace: input.app.Namespace,
			Labels:    configLabels(input.app.Name, configVersion),
			Data:      maps.Clone(map[string]string(input.model.Config[name])),
		}
		if err := controllerutil.SetControllerReference(input.app, configMap, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, configMap)
	}
	return nil
}

func (w *Workload) renderSecrets(input applyInput, configVersion string, objects *[]client.Object) error {
	prefix := input.app.Name + "-"
	for _, name := range slices.Sorted(maps.Keys(input.secrets)) {
		data := make(map[string][]byte, len(input.secrets[name]))
		for key, value := range input.secrets[name] {
			data[key] = []byte(value)
		}
		secret := &corev1.Secret{
			Name:      prefix + name,
			Namespace: input.app.Namespace,
			Labels:    configLabels(input.app.Name, configVersion),
			Type:      corev1.SecretTypeOpaque,
			Data:      data,
		}
		if err := controllerutil.SetControllerReference(input.app, secret, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, secret)
	}
	return nil
}

func (w *Workload) renderPVCs(input applyInput, configVersion string, objects *[]client.Object) error {
	statefulSetVolumes := map[string]struct{}{}
	otherVolumes := map[string]struct{}{}
	for _, workload := range input.model.Workload {
		for name := range workload.Mounts {
			if workload.EffectiveType() == StatefulSetWorkload {
				statefulSetVolumes[name] = struct{}{}
			} else {
				otherVolumes[name] = struct{}{}
			}
		}
	}

	prefix := input.app.Name + "-"
	for _, name := range slices.Sorted(maps.Keys(input.model.Volume)) {
		if _, ok := statefulSetVolumes[name]; ok {
			if _, other := otherVolumes[name]; !other {
				continue
			}
		}
		spec, err := persistentVolumeClaimSpec(input.model.Volume[name])
		if err != nil {
			return fmt.Errorf("volume %q: invalid size %q: %w", name, input.model.Volume[name], err)
		}
		claim := &corev1.PersistentVolumeClaim{
			Name:      prefix + name,
			Namespace: input.app.Namespace,
			Labels:    configLabels(input.app.Name, configVersion),
			Spec:      spec,
		}
		if err := controllerutil.SetControllerReference(input.app, claim, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, claim)
	}
	return nil
}

func (w *Workload) renderDeployments(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != DeploymentWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[sh.LabelBuildImage] = "true"
		}
		template, err := w.podTemplate(podTemplateInput{
			app:          input.app,
			workloadName: workloadName,
			workload:     workload,
			buildHash:    input.buildHash,
		})
		if err != nil {
			return err
		}
		deployment := &appsv1.Deployment{
			Name:      workloadResourceName(input.app.Name, workloadName),
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec: appsv1.DeploymentSpec{
				Replicas: new(int32(workload.ReplicaCount())),
				Selector: &metav1.LabelSelector{MatchLabels: maps.Clone(podLabels)},
				Template: template,
			},
		}
		if len(workload.Mounts) > 0 {
			deployment.Spec.Strategy.Type = appsv1.RecreateDeploymentStrategyType
		}
		if err := controllerutil.SetControllerReference(input.app, deployment, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, deployment)
	}
	return nil
}

func (w *Workload) renderStatefulSets(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != StatefulSetWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[sh.LabelBuildImage] = "true"
		}
		template, err := w.podTemplate(podTemplateInput{
			app:          input.app,
			workloadName: workloadName,
			workload:     workload,
			buildHash:    input.buildHash,
		})
		if err != nil {
			return err
		}
		resourceName := workloadResourceName(input.app.Name, workloadName)
		volumeClaimTemplates := make([]corev1.PersistentVolumeClaim, 0, len(workload.Mounts))
		for _, volumeName := range slices.Sorted(maps.Keys(workload.Mounts)) {
			spec, err := persistentVolumeClaimSpec(input.model.Volume[volumeName])
			if err != nil {
				return fmt.Errorf("workload %q: volume %q: invalid size %q: %w", workloadName, volumeName, input.model.Volume[volumeName], err)
			}
			volumeClaimTemplates = append(volumeClaimTemplates, corev1.PersistentVolumeClaim{
				Name: volumeName,
				Spec: spec,
			})
		}
		statefulSet := &appsv1.StatefulSet{
			Name:      resourceName,
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec: appsv1.StatefulSetSpec{
				Replicas:             new(int32(workload.ReplicaCount())),
				ServiceName:          resourceName,
				Selector:             &metav1.LabelSelector{MatchLabels: maps.Clone(podLabels)},
				Template:             template,
				VolumeClaimTemplates: volumeClaimTemplates,
			},
		}
		if err := controllerutil.SetControllerReference(input.app, statefulSet, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, statefulSet)
	}
	return nil
}

func (w *Workload) renderJobs(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != JobWorkload {
			continue
		}

		_, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		template, err := w.podTemplate(podTemplateInput{
			app:          input.app,
			workloadName: workloadName,
			workload:     workload,
			buildHash:    input.buildHash,
		})
		if err != nil {
			return err
		}
		template.Spec.RestartPolicy = corev1.RestartPolicyNever
		buildID := ""
		if isBuiltImage(workload) {
			buildID = sh.BuildID(input.buildHash)
			metadataLabels[sh.LabelBuildImage] = "true"
			metadataLabels[sh.LabelBuildID] = buildID
			template.Labels[sh.LabelBuildID] = buildID
		}
		replicas := int32(workload.ReplicaCount())
		job := &batchv1.Job{
			Name:      sh.WorkloadJobName(input.app.Name, workloadName, configVersion, buildID),
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec: batchv1.JobSpec{
				Parallelism: &replicas,
				Completions: &replicas,
				Template:    template,
			},
		}
		if err := controllerutil.SetControllerReference(input.app, job, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, job)
	}
	return nil
}

func (w *Workload) renderServices(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if len(workload.Ports) == 0 {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		servicePorts := make([]corev1.ServicePort, 0, len(workload.Ports))
		seenPorts := map[int]struct{}{}
		for _, port := range workload.Ports {
			if _, ok := seenPorts[port]; ok {
				continue
			}
			seenPorts[port] = struct{}{}
			servicePorts = append(servicePorts, corev1.ServicePort{
				Name:       fmt.Sprintf("port-%d", port),
				Port:       int32(port),
				TargetPort: intstr.FromInt32(int32(port)),
				Protocol:   corev1.ProtocolTCP,
			})
		}
		service := &corev1.Service{
			Name:      workloadResourceName(input.app.Name, workloadName),
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec: corev1.ServiceSpec{
				Selector: maps.Clone(podLabels),
				Ports:    servicePorts,
			},
		}
		if err := controllerutil.SetControllerReference(input.app, service, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, service)
	}
	return nil
}

func (w *Workload) renderIngresses(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if len(workload.Routes) == 0 {
			continue
		}

		_, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		resourceName := workloadResourceName(input.app.Name, workloadName)
		rules := make([]networkingv1.IngressRule, 0, len(workload.Routes))
		for _, route := range workload.Routes {
			rules = append(rules, networkingv1.IngressRule{
				Host: route.Host,
				HTTP: &networkingv1.HTTPIngressRuleValue{
					Paths: []networkingv1.HTTPIngressPath{
						{
							Path:     "/",
							PathType: new(networkingv1.PathTypePrefix),
							Backend: networkingv1.IngressBackend{
								Service: &networkingv1.IngressServiceBackend{
									Name: resourceName,
									Port: networkingv1.ServiceBackendPort{Number: int32(route.Port)},
								},
							},
						},
					},
				},
			})
		}
		ingress := &networkingv1.Ingress{
			Name:      resourceName,
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec:      networkingv1.IngressSpec{Rules: rules},
		}
		if err := controllerutil.SetControllerReference(input.app, ingress, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, ingress)
	}
	return nil
}

func (w *Workload) toUnstructured(object client.Object) (*unstructured.Unstructured, error) {
	if existing, ok := object.(*unstructured.Unstructured); ok {
		copied := existing.DeepCopy()
		delete(copied.Object, "status")
		return copied, nil
	}

	kinds, _, err := w.scheme.ObjectKinds(object)
	if err != nil {
		return nil, err
	}
	data, err := runtime.DefaultUnstructuredConverter.ToUnstructured(object)
	if err != nil {
		return nil, err
	}
	unstructuredObject := &unstructured.Unstructured{Object: data}
	unstructuredObject.SetGroupVersionKind(kinds[0])
	delete(unstructuredObject.Object, "status")
	return unstructuredObject, nil
}

func persistentVolumeClaimSpec(size string) (corev1.PersistentVolumeClaimSpec, error) {
	quantity, err := resource.ParseQuantity(size)
	if err != nil {
		return corev1.PersistentVolumeClaimSpec{}, err
	}
	return corev1.PersistentVolumeClaimSpec{
		AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
		StorageClassName: new(longhornStorageClass),
		Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceStorage: quantity},
		},
	}, nil
}

