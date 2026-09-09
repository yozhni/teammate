package docs

import (
	"testing"
)

func TestCollectK8s_Manifest(t *testing.T) {
	c := &KubernetesCollector{}
	input := []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: default
spec:
  replicas: 2
`)
	chunks, err := c.Collect("deployment.yaml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, want 1", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "k8s_manifest" {
		t.Errorf("config_type = %q, want k8s_manifest", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "Deployment/web" {
		t.Errorf("Name = %q, want Deployment/web", chunks[0].Name)
	}
	if chunks[0].Metadata["kind"] != "Deployment" {
		t.Errorf("kind = %q, want Deployment", chunks[0].Metadata["kind"])
	}
	if chunks[0].Metadata["api_version"] != "apps/v1" {
		t.Errorf("api_version = %q, want apps/v1", chunks[0].Metadata["api_version"])
	}
}

func TestCollectK8s_MultiDocument(t *testing.T) {
	c := &KubernetesCollector{}
	input := []byte(`apiVersion: v1
kind: Service
metadata:
  name: api
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: config
`)
	chunks, err := c.Collect("resources.yaml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "Service/api" {
		t.Errorf("chunks[0] Name = %q, want Service/api", chunks[0].Name)
	}
	if chunks[1].Name != "ConfigMap/config" {
		t.Errorf("chunks[1] Name = %q, want ConfigMap/config", chunks[1].Name)
	}
}

func TestCollectK8s_NonManifest(t *testing.T) {
	c := &KubernetesCollector{}
	input := []byte("version: 3\nservices:\n  api:\n    image: nginx\n")
	chunks, err := c.Collect("docker-compose.yml", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	// No `kind:` key -> no chunks, so it is not double-collected.
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0 for non-manifest", len(chunks))
	}
}

func TestYamlNoDoubleCollect(t *testing.T) {
	dc := &DockerfileCollector{}
	kc := &KubernetesCollector{}
	k8sInput := []byte("apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\n")
	composeInput := []byte("services:\n  db:\n    image: postgres:16\n")

	// A k8s manifest yields chunks from KubernetesCollector only.
	kchunks, err := kc.Collect("secret.yaml", k8sInput)
	if err != nil {
		t.Fatalf("k8s Collect() error: %v", err)
	}
	if len(kchunks) != 1 || kchunks[0].Metadata["config_type"] != "k8s_manifest" {
		t.Errorf("k8s manifest should produce k8s_manifest chunk")
	}
	dchunks, err := dc.Collect("secret.yaml", k8sInput)
	if err != nil {
		t.Fatalf("dockerfile Collect() error: %v", err)
	}
	if len(dchunks) != 0 {
		t.Errorf("DockerfileCollector should not collect a k8s manifest, got %d chunks", len(dchunks))
	}

	// A compose file yields chunks from DockerfileCollector only.
	dchunks, err = dc.Collect("docker-compose.yml", composeInput)
	if err != nil {
		t.Fatalf("dockerfile Collect() error: %v", err)
	}
	if len(dchunks) != 1 || dchunks[0].Metadata["config_type"] != "compose_service" {
		t.Errorf("compose file should produce compose_service chunk")
	}
	kchunks, err = kc.Collect("docker-compose.yml", composeInput)
	if err != nil {
		t.Fatalf("k8s Collect() error: %v", err)
	}
	if len(kchunks) != 0 {
		t.Errorf("KubernetesCollector should not collect a compose file, got %d chunks", len(kchunks))
	}
}
