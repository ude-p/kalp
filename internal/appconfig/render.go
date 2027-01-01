package appconfig

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

type applyInput struct {
	app        *v1alpha1.Application
	model      *App
	secrets    SecretGroups
	buildHash  string
	configHash string
}

func (w *Manager) renderDesired(input applyInput, configVersion string) ([]*unstructured.Unstructured, error) {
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

func (w *Manager) renderConfigMaps(input applyInput, configVersion string, objects *[]client.Object) error {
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

func (w *Manager) renderSecrets(input applyInput, configVersion string, objects *[]client.Object) error {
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

func (w *Manager) renderPVCs(input applyInput, configVersion string, objects *[]client.Object) error {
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

func (w *Manager) renderDeployments(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != DeploymentWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[sh.LabelBuildImage] = "true"
			metadataLabels[sh.LabelBuildName] = sh.BuildName(workload.Image.Target)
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

func (w *Manager) renderStatefulSets(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if workload.EffectiveType() != StatefulSetWorkload {
			continue
		}

		podLabels, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		if isBuiltImage(workload) {
			metadataLabels[sh.LabelBuildImage] = "true"
			metadataLabels[sh.LabelBuildName] = sh.BuildName(workload.Image.Target)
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

func (w *Manager) renderJobs(input applyInput, configVersion string, objects *[]client.Object) error {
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
			metadataLabels[sh.LabelBuildName] = sh.BuildName(workload.Image.Target)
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

func (w *Manager) renderServices(input applyInput, configVersion string, objects *[]client.Object) error {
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

const certManagerClusterIssuerAnnotation = "cert-manager.io/cluster-issuer"

func (w *Manager) renderIngresses(input applyInput, configVersion string, objects *[]client.Object) error {
	for _, workloadName := range slices.Sorted(maps.Keys(input.model.Workload)) {
		workload := input.model.Workload[workloadName]
		if len(workload.Routes) == 0 {
			continue
		}

		_, metadataLabels := workloadLabels(input.app.Name, workloadName, configVersion)
		resourceName := workloadResourceName(input.app.Name, workloadName)
		pathsByHost := map[string][]networkingv1.HTTPIngressPath{}
		tlsHosts := map[string]string{}
		for _, route := range workload.Routes {
			paths := route.Paths
			if len(paths) == 0 {
				paths = []string{"/"}
			}
			for _, path := range paths {
				pathsByHost[route.Host] = append(pathsByHost[route.Host], networkingv1.HTTPIngressPath{
					Path:     path,
					PathType: new(networkingv1.PathTypePrefix),
					Backend: networkingv1.IngressBackend{
						Service: &networkingv1.IngressServiceBackend{
							Name: resourceName,
							Port: networkingv1.ServiceBackendPort{Number: int32(route.Port)},
						},
					},
				})
			}
			if route.TLS {
				tlsHosts[route.Host] = tlsSecretName(route.Host)
			}
		}

		rules := make([]networkingv1.IngressRule, 0, len(pathsByHost))
		for _, host := range slices.Sorted(maps.Keys(pathsByHost)) {
			paths := pathsByHost[host]
			slices.SortFunc(paths, func(a, b networkingv1.HTTPIngressPath) int {
				if a.Path != b.Path {
					return strings.Compare(a.Path, b.Path)
				}
				if a.Backend.Service.Port.Number < b.Backend.Service.Port.Number {
					return -1
				}
				if a.Backend.Service.Port.Number > b.Backend.Service.Port.Number {
					return 1
				}
				return 0
			})
			rules = append(rules, networkingv1.IngressRule{
				Host: host,
				HTTP: &networkingv1.HTTPIngressRuleValue{Paths: paths},
			})
		}

		var annotations map[string]string
		tlsBySecret := map[string][]string{}
		for host, secretName := range tlsHosts {
			tlsBySecret[secretName] = append(tlsBySecret[secretName], host)
		}
		tls := make([]networkingv1.IngressTLS, 0, len(tlsBySecret))
		for _, secretName := range slices.Sorted(maps.Keys(tlsBySecret)) {
			hosts := slices.Sorted(slices.Values(tlsBySecret[secretName]))
			tls = append(tls, networkingv1.IngressTLS{Hosts: hosts, SecretName: secretName})
		}
		if len(tls) > 0 {
			annotations = map[string]string{
				certManagerClusterIssuerAnnotation: certManagerIssuer(),
			}
		}

		ingress := &networkingv1.Ingress{
			Name:        resourceName,
			Namespace:   input.app.Namespace,
			Labels:      maps.Clone(metadataLabels),
			Annotations: annotations,
			Spec: networkingv1.IngressSpec{
				Rules: rules,
				TLS:   tls,
			},
		}
		if className := strings.TrimSpace(os.Getenv("KALP_INGRESS_CLASS")); className != "" {
			ingress.Spec.IngressClassName = new(className)
		}
		if err := controllerutil.SetControllerReference(input.app, ingress, w.scheme); err != nil {
			return err
		}
		*objects = append(*objects, ingress)
	}
	return nil
}

func certManagerIssuer() string {
	issuer := strings.TrimSpace(os.Getenv("KALP_CERT_MANAGER_ISSUER"))
	if issuer == "" {
		return "letsencrypt"
	}
	return issuer
}

func tlsSecretName(host string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(host) {
		switch {
		case r == '*':
			b.WriteString("wildcard")
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		name = "kalp"
	}
	return name + "-tls"
}

func (w *Manager) toUnstructured(object client.Object) (*unstructured.Unstructured, error) {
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
	storageClass := longhornStorageClass
	if os.Getenv("APP_ENV") == "dev" {
		storageClass = localPathStorageClass
	}
	return corev1.PersistentVolumeClaimSpec{
		AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
		StorageClassName: new(storageClass),
		Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceStorage: quantity},
		},
	}, nil
}

const (
	longhornStorageClass  = "longhorn"
	localPathStorageClass = "local-path"
)

func workloadResourceName(appName, workloadName string) string {
	return appName + "-" + workloadName
}

func workloadLabels(appName, workloadName, configVersion string) (map[string]string, map[string]string) {
	podLabels := map[string]string{
		sh.LabelApplication: appName,
		sh.LabelWorkload:    workloadName,
	}
	metadataLabels := configLabels(appName, configVersion)
	metadataLabels[sh.LabelWorkload] = workloadName
	return podLabels, metadataLabels
}


type podTemplateInput struct {
	app          *v1alpha1.Application
	workloadName string
	workload     WorkloadSpec
	buildHash    string
}

func (w *Manager) podTemplate(input podTemplateInput) (corev1.PodTemplateSpec, error) {
	app := input.app
	workload := input.workload
	buildHash := input.buildHash
	prefix := app.Name + "-"
	podLabels := map[string]string{
		sh.LabelApplication: app.Name,
		sh.LabelWorkload:    input.workloadName,
		sh.LabelComponent:   sh.ComponentWorkload,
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

	env := make([]corev1.EnvVar, 0, len(workload.Env)+4)
	podEnv := []corev1.EnvVar{
		{
			Name: "POD_NAME",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"},
			},
		},
		{
			Name: "POD_NAMESPACE",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.namespace"},
			},
		},
		{
			Name: "POD_IP",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{FieldPath: "status.podIP"},
			},
		},
		{
			Name: "NODE_NAME",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{FieldPath: "spec.nodeName"},
			},
		},
	}
	for _, variable := range podEnv {
		if _, ok := workload.Env[variable.Name]; ok {
			continue
		}
		env = append(env, variable)
	}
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
		if workload.EffectiveType() == StatefulSetWorkload {
			continue
		}
		volumes = append(volumes, corev1.Volume{
			Name: name,
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: prefix + name,
			},
		})
	}

	image := workload.Image.URL
	if isBuiltImage(workload) {
		if buildHash == "" {
			return corev1.PodTemplateSpec{}, fmt.Errorf("workload %q: build hash is required", input.workloadName)
		}
		image = sh.BuildImageRepository(app.Spec.Registry, app.Name, workload.Image.Target) + ":" + buildHash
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

func configLabels(appName, configVersion string) map[string]string {
	return map[string]string{
		sh.LabelApplication: appName,
		sh.LabelManagedBy:   sh.ManagedByConfig,
		sh.LabelConfigHash:  configVersion,
	}
}
