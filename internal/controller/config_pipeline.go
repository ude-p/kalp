package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/keyring"
	"github.com/ude-p/kalp/internal/model"
	"github.com/ude-p/kalp/internal/shared"
)

const (
	longhornStorageClass = "longhorn"
	buildImageReference  = "kalp://build"
	applicationLabel     = "kalp.io/application"
	workloadLabel        = "kalp.io/workload"
	managedByLabel       = "kalp.io/managed-by"
	managedByConfig      = "config"
	configHashLabel      = "kalp.io/config-hash"
	buildImageLabel      = "kalp.io/build-image"
	componentLabel       = "kalp.io/component"
)

func (r *ApplicationReconciler) reconcileConfig(ctx context.Context, app *v1alpha1.Application, source Source, privateKey, buildHash string) (bool, error) {
	configFiles := maps.Clone(source.ConfigFiles)
	if encrypted, ok := configFiles[model.SecretsFile]; ok {
		if privateKey == "" {
			if _, failErr := r.fail(ctx, app, "MissingKey", errors.New("application key secret not found")); failErr != nil {
				return false, failErr
			}
			return false, nil
		}
		plaintext, err := keyring.DecryptYAML(encrypted, privateKey)
		if err != nil {
			if _, failErr := r.fail(ctx, app, "InvalidSecrets", err); failErr != nil {
				return false, failErr
			}
			return false, nil
		}
		configFiles[model.SecretsFile] = plaintext
	}

	bundle := &model.Bundle{}
	if err := bundle.Load(configFiles); err != nil {
		if _, failErr := r.fail(ctx, app, "InvalidConfiguration", err); failErr != nil {
			return false, failErr
		}
		return false, nil
	}
	if err := bundle.Validate(app.Namespace); err != nil {
		if _, failErr := r.fail(ctx, app, "InvalidConfiguration", err); failErr != nil {
			return false, failErr
		}
		return false, nil
	}

	resolved := bundle.Resolve(app.Spec.Environment)
	if err := r.applyObjects(ctx, applyInput{
		app:        app,
		model:      resolved,
		secrets:    bundle.Secrets,
		manifests:  bundle.Manifests,
		buildHash:  buildHash,
		configHash: source.ConfigHash,
	}); err != nil {
		return false, err
	}
	return true, nil
}

type applyInput struct {
	app        *v1alpha1.Application
	model      *model.App
	secrets    model.SecretGroups
	manifests  map[string][]byte
	buildHash  string
	configHash string
}

func (r *ApplicationReconciler) applyObjects(ctx context.Context, input applyInput) error {
	configVersion := input.configHash
	if len(configVersion) > 16 {
		configVersion = configVersion[:16]
	}

	if err := r.applyConfigMaps(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applySecrets(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyPVCs(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyManifests(ctx, input.app, input.manifests); err != nil {
		return err
	}
	if err := r.applyDeployments(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyStatefulSets(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyJobs(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyServices(ctx, input, configVersion); err != nil {
		return err
	}
	if err := r.applyIngresses(ctx, input, configVersion); err != nil {
		return err
	}

	return r.pruneConfig(ctx, input.app, configVersion)
}

func (r *ApplicationReconciler) applyConfigMaps(ctx context.Context, input applyInput, configVersion string) error {
	prefix := input.app.Name + "-"
	for _, name := range slices.Sorted(maps.Keys(input.model.Config)) {
		configMap := &corev1.ConfigMap{
			Name:      prefix + name,
			Namespace: input.app.Namespace,
			Labels:    configLabels(input.app.Name, configVersion),
			Data:      maps.Clone(map[string]string(input.model.Config[name])),
		}
		if err := controllerutil.SetControllerReference(input.app, configMap, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, configMap); err != nil {
			return fmt.Errorf("apply configmap %q: %w", name, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applySecrets(ctx context.Context, input applyInput, configVersion string) error {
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
		if err := controllerutil.SetControllerReference(input.app, secret, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, secret); err != nil {
			return fmt.Errorf("apply secret %q: %w", name, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyPVCs(ctx context.Context, input applyInput, configVersion string) error {
	statefulSetVolumes := map[string]struct{}{}
	otherVolumes := map[string]struct{}{}
	for _, workload := range input.model.Workload {
		for name := range workload.Mounts {
			if workload.EffectiveType() == model.StatefulSetWorkload {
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
		if err := controllerutil.SetControllerReference(input.app, claim, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, claim); err != nil {
			return fmt.Errorf("apply volume %q: %w", name, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyManifests(ctx context.Context, app *v1alpha1.Application, manifests map[string][]byte) error {
	for _, name := range slices.Sorted(maps.Keys(manifests)) {
		decoder := k8syaml.NewYAMLOrJSONDecoder(bytes.NewReader(manifests[name]), 4096)
		for {
			var object unstructured.Unstructured
			err := decoder.Decode(&object)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("decode manifests/%s: %w", name, err)
			}
			if len(object.Object) == 0 {
				continue
			}

			namespaced, err := r.IsObjectNamespaced(&object)
			if err != nil {
				return fmt.Errorf("resolve manifests/%s: %w", name, err)
			}
			if namespaced && object.GetNamespace() == "" {
				object.SetNamespace(app.Namespace)
			}
			if namespaced && object.GetNamespace() == app.Namespace {
				if err := controllerutil.SetOwnerReference(app, &object, r.Scheme); err != nil {
					return fmt.Errorf("set owner for manifests/%s: %w", name, err)
				}
			}

			if err := r.Apply(
				ctx,
				client.ApplyConfigurationFromUnstructured(&object),
				client.FieldOwner("kalp"),
				client.ForceOwnership,
			); err != nil {
				return fmt.Errorf("apply manifests/%s: %w", name, err)
			}
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyDeployments(ctx context.Context, input applyInput, configVersion string) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != model.DeploymentWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[buildImageLabel] = "true"
		}
		template, err := r.podTemplate(podTemplateInput{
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
		if err := controllerutil.SetControllerReference(input.app, deployment, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, deployment); err != nil {
			return fmt.Errorf("apply deployment %q: %w", workloadName, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyStatefulSets(ctx context.Context, input applyInput, configVersion string) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != model.StatefulSetWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[buildImageLabel] = "true"
		}
		template, err := r.podTemplate(podTemplateInput{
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
		if err := controllerutil.SetControllerReference(input.app, statefulSet, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, statefulSet); err != nil {
			return fmt.Errorf("apply statefulset %q: %w", workloadName, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyJobs(ctx context.Context, input applyInput, configVersion string) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != model.JobWorkload {
			continue
		}

		_, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		template, err := r.podTemplate(podTemplateInput{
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
			buildID = shared.BuildID(input.buildHash)
			metadataLabels[buildImageLabel] = "true"
			metadataLabels[buildIDLabel] = buildID
			template.Labels[buildIDLabel] = buildID
		}
		replicas := int32(workload.ReplicaCount())
		job := &batchv1.Job{
			Name:      workloadJobName(input.app.Name, workloadName, configVersion, buildID),
			Namespace: input.app.Namespace,
			Labels:    maps.Clone(metadataLabels),
			Spec: batchv1.JobSpec{
				Parallelism: &replicas,
				Completions: &replicas,
				Template:    template,
			},
		}
		if err := controllerutil.SetControllerReference(input.app, job, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, job); err != nil {
			return fmt.Errorf("apply job %q: %w", workloadName, err)
		}
	}
	return nil
}

func workloadJobName(appName, workloadName, configVersion, buildID string) string {
	seed := appName + "\n" + workloadName + "\n" + configVersion
	if buildID != "" {
		seed += "\n" + buildID
	}
	sum := sha256.Sum256([]byte(seed))
	return "kalp-job-" + hex.EncodeToString(sum[:])[:16]
}

func (r *ApplicationReconciler) applyServices(ctx context.Context, input applyInput, configVersion string) error {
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
		if err := controllerutil.SetControllerReference(input.app, service, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, service); err != nil {
			return fmt.Errorf("apply service %q: %w", workloadName, err)
		}
	}
	return nil
}

func (r *ApplicationReconciler) applyIngresses(ctx context.Context, input applyInput, configVersion string) error {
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
		if err := controllerutil.SetControllerReference(input.app, ingress, r.Scheme); err != nil {
			return err
		}
		if err := r.applyObject(ctx, ingress); err != nil {
			return fmt.Errorf("apply ingress %q: %w", workloadName, err)
		}
	}
	return nil
}

func workloadResourceName(appName, workloadName string) string {
	return appName + "-" + workloadName
}

func workloadLabels(appName, workloadName, configVersion string) (map[string]string, map[string]string) {
	podLabels := map[string]string{
		applicationLabel: appName,
		workloadLabel:    workloadName,
	}
	metadataLabels := configLabels(appName, configVersion)
	metadataLabels[workloadLabel] = workloadName
	return podLabels, metadataLabels
}

func isBuiltImage(workload model.Workload) bool {
	return workload.Image != nil && *workload.Image == buildImageReference
}

type podTemplateInput struct {
	app          *v1alpha1.Application
	workloadName string
	workload     model.Workload
	buildHash    string
}

func (r *ApplicationReconciler) podTemplate(input podTemplateInput) (corev1.PodTemplateSpec, error) {
	app := input.app
	workload := input.workload
	buildHash := input.buildHash
	prefix := app.Name + "-"
	podLabels := map[string]string{
		applicationLabel: app.Name,
		workloadLabel:    input.workloadName,
		componentLabel:   "workload",
	}

	var resources corev1.ResourceRequirements
	for _, field := range []struct {
		name  corev1.ResourceName
		value *string
	}{
		{name: corev1.ResourceCPU, value: workload.CPU},
		{name: corev1.ResourceMemory, value: workload.Memory},
	} {
		if field.value == nil {
			continue
		}
		quantity, err := resource.ParseQuantity(*field.value)
		if err != nil {
			return corev1.PodTemplateSpec{}, fmt.Errorf("workload %q: invalid %s %q: %w", input.workloadName, field.name, *field.value, err)
		}
		if resources.Requests == nil {
			resources.Requests = corev1.ResourceList{}
		}
		if resources.Limits == nil {
			resources.Limits = corev1.ResourceList{}
		}
		resources.Requests[field.name] = quantity
		resources.Limits[field.name] = quantity
	}

	env := make([]corev1.EnvVar, 0, len(workload.Env))
	for _, name := range slices.Sorted(maps.Keys(workload.Env)) {
		env = append(env, corev1.EnvVar{Name: name, Value: workload.Env[name]})
	}

	envFrom := make([]corev1.EnvFromSource, 0, len(workload.Config)+len(workload.Secrets))
	for _, name := range workload.Config {
		envFrom = append(envFrom, corev1.EnvFromSource{
			ConfigMapRef: &corev1.ConfigMapEnvSource{
				Name: prefix + name,
			},
		})
	}
	for _, name := range workload.Secrets {
		envFrom = append(envFrom, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				Name: prefix + name,
			},
		})
	}

	containerPorts := make([]corev1.ContainerPort, 0, len(workload.Ports))
	for _, port := range workload.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			ContainerPort: int32(port),
			Protocol:      corev1.ProtocolTCP,
		})
	}

	volumeMounts := make([]corev1.VolumeMount, 0, len(workload.Mounts))
	volumes := make([]corev1.Volume, 0, len(workload.Mounts))
	for _, name := range slices.Sorted(maps.Keys(workload.Mounts)) {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      name,
			MountPath: workload.Mounts[name],
		})
		if workload.EffectiveType() == model.StatefulSetWorkload {
			continue
		}
		volumes = append(volumes, corev1.Volume{
			Name: name,
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: prefix + name,
			},
		})
	}

	image := *workload.Image
	if isBuiltImage(workload) {
		image = strings.TrimRight(app.Spec.Registry, "/") + "/" + app.Name + ":" + buildHash
	}

	return corev1.PodTemplateSpec{
		Labels: maps.Clone(podLabels),
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:         input.workloadName,
					Image:        image,
					Command:      workload.Command,
					Args:         workload.Args,
					Ports:        containerPorts,
					Env:          env,
					EnvFrom:      envFrom,
					Resources:    resources,
					VolumeMounts: volumeMounts,
				},
			},
			Volumes:       volumes,
			RestartPolicy: corev1.RestartPolicyAlways,
		},
	}, nil
}

func (r *ApplicationReconciler) applyObject(ctx context.Context, object client.Object) error {
	kinds, _, err := r.Scheme.ObjectKinds(object)
	if err != nil {
		return err
	}
	data, err := runtime.DefaultUnstructuredConverter.ToUnstructured(object)
	if err != nil {
		return err
	}
	unstructuredObject := &unstructured.Unstructured{Object: data}
	unstructuredObject.SetGroupVersionKind(kinds[0])
	delete(unstructuredObject.Object, "status")

	return r.Apply(
		ctx,
		client.ApplyConfigurationFromUnstructured(unstructuredObject),
		client.FieldOwner("kalp"),
		client.ForceOwnership,
	)
}

func (r *ApplicationReconciler) pruneConfig(ctx context.Context, app *v1alpha1.Application, configVersion string) error {
	lists := []client.ObjectList{
		&corev1.ConfigMapList{},
		&corev1.SecretList{},
		&corev1.PersistentVolumeClaimList{},
		&appsv1.DeploymentList{},
		&appsv1.StatefulSetList{},
		&batchv1.JobList{},
		&corev1.ServiceList{},
		&networkingv1.IngressList{},
	}
	selector := client.MatchingLabels{
		applicationLabel: app.Name,
		managedByLabel:   managedByConfig,
	}

	for _, list := range lists {
		if err := r.List(ctx, list, client.InNamespace(app.Namespace), selector); err != nil {
			return err
		}
		items, err := apimeta.ExtractList(list)
		if err != nil {
			return err
		}
		for _, item := range items {
			object, ok := item.(client.Object)
			if !ok {
				continue
			}
			if object.GetLabels()[configHashLabel] == configVersion {
				continue
			}
			if err := r.Delete(ctx, object); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("prune %q: %w", object.GetName(), err)
			}
		}
	}

	return nil
}

func configLabels(appName, configVersion string) map[string]string {
	return map[string]string{
		applicationLabel: appName,
		managedByLabel:   managedByConfig,
		configHashLabel:  configVersion,
	}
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
