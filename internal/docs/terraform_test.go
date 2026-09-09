package docs

import (
	"testing"
)

func TestCollectTerraform_Resources(t *testing.T) {
	c := &TerraformCollector{}
	input := []byte(`provider "aws" {
  region = "us-east-1"
}

resource "aws_instance" "web" {
  ami = "ami-123"
}

resource "aws_s3_bucket" "data" {}
`)
	chunks, err := c.Collect("main.tf", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "tf_provider" {
		t.Errorf("chunks[0] config_type = %q, want tf_provider", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "aws" {
		t.Errorf("chunks[0] Name = %q, want aws", chunks[0].Name)
	}
	if chunks[1].Name != "aws_instance.web" {
		t.Errorf("chunks[1] Name = %q, want aws_instance.web", chunks[1].Name)
	}
	if chunks[2].Name != "aws_s3_bucket.data" {
		t.Errorf("chunks[2] Name = %q, want aws_s3_bucket.data", chunks[2].Name)
	}
}

func TestCollectTerraform_VariablesAndModules(t *testing.T) {
	c := &TerraformCollector{}
	input := []byte(`variable "region" {
  default = "us-east-1"
}

variable "instance_type" {}

module "vpc" {
  source = "./modules/vpc"
}
`)
	chunks, err := c.Collect("main.tf", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}
	if chunks[0].Metadata["config_type"] != "tf_variable" {
		t.Errorf("chunks[0] config_type = %q, want tf_variable", chunks[0].Metadata["config_type"])
	}
	if chunks[0].Name != "region" {
		t.Errorf("chunks[0] Name = %q, want region", chunks[0].Name)
	}
	if chunks[1].Name != "instance_type" {
		t.Errorf("chunks[1] Name = %q, want instance_type", chunks[1].Name)
	}
	if chunks[2].Metadata["config_type"] != "tf_module" {
		t.Errorf("chunks[2] config_type = %q, want tf_module", chunks[2].Metadata["config_type"])
	}
	if chunks[2].Name != "vpc" {
		t.Errorf("chunks[2] Name = %q, want vpc", chunks[2].Name)
	}
}

func TestCollectTerraform_NoMatch(t *testing.T) {
	c := &TerraformCollector{}
	input := []byte("# just a comment\n\nterraform {\n  required_version = \">= 1.0\"\n}\n")
	chunks, err := c.Collect("main.tf", input)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0", len(chunks))
	}
}
