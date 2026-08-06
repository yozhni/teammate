package docs

import (
	"testing"
)

func TestCollectPlantUML_Sequence(t *testing.T) {
	c := &MermaidCollector{}
	text := "@startuml\nparticipant A\nA -> B: hello\n@enduml"
	lines := []string{"@startuml", "participant A", "A -> B: hello", "@enduml"}

	chunks := c.collectPlantUML("diagram.puml", text, lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "sequence" {
		t.Errorf("expected name 'sequence', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["diagram_type"] != "sequence" {
		t.Errorf("expected diagram_type 'sequence', got %q", chunks[0].Metadata["diagram_type"])
	}
	if chunks[0].Metadata["format"] != "plantuml" {
		t.Errorf("expected format 'plantuml', got %q", chunks[0].Metadata["format"])
	}
}

func TestCollectPlantUML_Activity(t *testing.T) {
	c := &MermaidCollector{}
	text := "@startuml\n|Start|\n:do something;\n|End|\n@enduml"
	lines := []string{"@startuml", "|Start|", ":do something;", "|End|", "@enduml"}

	chunks := c.collectPlantUML("diagram.puml", text, lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "activity" {
		t.Errorf("expected name 'activity', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["diagram_type"] != "activity" {
		t.Errorf("expected diagram_type 'activity', got %q", chunks[0].Metadata["diagram_type"])
	}
}

func TestCollectPlantUML_Class(t *testing.T) {
	c := &MermaidCollector{}
	text := "@startuml\nclass User {\n  +name: String\n}\n@enduml"
	lines := []string{"@startuml", "class User {", "  +name: String", "}", "@enduml"}

	chunks := c.collectPlantUML("diagram.puml", text, lines)

	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	if chunks[0].Name != "class" {
		t.Errorf("expected name 'class', got %q", chunks[0].Name)
	}
	if chunks[0].Metadata["diagram_type"] != "class" {
		t.Errorf("expected diagram_type 'class', got %q", chunks[0].Metadata["diagram_type"])
	}
}
