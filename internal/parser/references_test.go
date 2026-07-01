package parser

import (
	"testing"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

func TestExtractReferences_GoFunctionCalls(t *testing.T) {
	src := []byte(`package main

import "fmt"

func main() {
	fmt.Println("hello")
	helper()
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	callRefs := filterByKind(refs, RefCall)
	if len(callRefs) < 2 {
		t.Errorf("expected at least 2 call references, got %d", len(callRefs))
	}

	foundPrintln := false
	foundHelper := false
	for _, ref := range callRefs {
		if ref.Name == "fmt.Println" {
			foundPrintln = true
		}
		if ref.Name == "helper" {
			foundHelper = true
		}
	}

	if !foundPrintln {
		t.Error("expected to find fmt.Println call")
	}
	if !foundHelper {
		t.Error("expected to find helper call")
	}
}

func TestExtractReferences_GoImports(t *testing.T) {
	src := []byte(`package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("hello")
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	importRefs := filterByKind(refs, RefImport)
	if len(importRefs) < 2 {
		t.Errorf("expected at least 2 import references, got %d", len(importRefs))
	}

	foundFmt := false
	foundOs := false
	for _, ref := range importRefs {
		if ref.Name == "fmt" {
			foundFmt = true
		}
		if ref.Name == "os" {
			foundOs = true
		}
	}

	if !foundFmt {
		t.Error("expected to find fmt import")
	}
	if !foundOs {
		t.Error("expected to find os import")
	}
}

func TestExtractReferences_GoTypes(t *testing.T) {
	src := []byte(`package main

type Database struct {
	Name string
}

func main() {
	db := Database{Name: "test"}
	_ = db
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	typeRefs := filterByKind(refs, RefType)
	if len(typeRefs) < 1 {
		t.Errorf("expected at least 1 type reference, got %d", len(typeRefs))
	}

	foundDatabase := false
	for _, ref := range typeRefs {
		if ref.Name == "Database" {
			foundDatabase = true
		}
	}

	if !foundDatabase {
		t.Error("expected to find Database type")
	}
}

func TestExtractReferences_ExternalVsInternal(t *testing.T) {
	src := []byte(`package main

import "fmt"

func main() {
	fmt.Println("hello")
	helper()
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	callRefs := filterByKind(refs, RefCall)
	for _, ref := range callRefs {
		if ref.Name == "fmt.Println" && !ref.IsExternal {
			t.Error("expected fmt.Println to be marked as external")
		}
		if ref.Name == "helper" && ref.IsExternal {
			t.Error("expected helper to be marked as internal")
		}
	}
}

func TestExtractReferencesFromChunks(t *testing.T) {
	chunks := []Chunk{
		{Type: ChunkFunction, Name: "main", StartRow: 0, EndRow: 10},
		{Type: ChunkFunction, Name: "helper", StartRow: 12, EndRow: 20},
		{Type: ChunkImport, Name: "fmt", StartRow: 2, EndRow: 2},
	}

	refs := ExtractReferencesFromChunks(chunks, nil, nil, "main.go")

	if len(refs) != 3 {
		t.Errorf("expected 3 references, got %d", len(refs))
	}

	foundMain := false
	foundHelper := false
	foundFmt := false
	for _, ref := range refs {
		if ref.Name == "main" && ref.Kind == RefType {
			foundMain = true
		}
		if ref.Name == "helper" && ref.Kind == RefType {
			foundHelper = true
		}
		if ref.Name == "fmt" && ref.Kind == RefImport {
			foundFmt = true
		}
	}

	if !foundMain {
		t.Error("expected to find main function reference")
	}
	if !foundHelper {
		t.Error("expected to find helper function reference")
	}
	if !foundFmt {
		t.Error("expected to find fmt import reference")
	}
}

func filterByKind(refs []Reference, kind ReferenceKind) []Reference {
	var result []Reference
	for _, ref := range refs {
		if ref.Kind == kind {
			result = append(result, ref)
		}
	}
	return result
}

func TestExtractReferences_FindsAllFunctionCalls(t *testing.T) {
	src := []byte(`package main

import "fmt"

func main() {
	fmt.Println("a")
	fmt.Println("b")
	helper()
	validate()
	log.Println("c")
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	callRefs := filterByKind(refs, RefCall)
	if len(callRefs) < 5 {
		t.Errorf("expected at least 5 calls, got %d", len(callRefs))
	}
}

func TestExtractReferences_CorrectImportPaths(t *testing.T) {
	src := []byte(`package main

import "github.com/spf13/cobra"

func main() {
	cobra.Command{}
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	importRefs := filterByKind(refs, RefImport)
	if len(importRefs) == 0 {
		t.Fatal("no imports found")
	}

	found := false
	for _, ref := range importRefs {
		if ref.Name == "github.com/spf13/cobra" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected full import path 'github.com/spf13/cobra'")
	}
}

func TestExtractReferences_NestedFunctionCalls(t *testing.T) {
	src := []byte(`package main

import "fmt"

func main() {
	fmt.Println(helper())
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	callRefs := filterByKind(refs, RefCall)

	foundPrintln := false
	foundHelper := false
	for _, ref := range callRefs {
		if ref.Name == "fmt.Println" {
			foundPrintln = true
		}
		if ref.Name == "helper" {
			foundHelper = true
		}
	}

	if !foundPrintln {
		t.Error("expected fmt.Println call")
	}
	if !foundHelper {
		t.Error("expected helper call")
	}
}

func TestExtractReferences_EmptyFile(t *testing.T) {
	src := []byte(`package main`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "empty.go")

	if len(refs) != 0 {
		t.Errorf("expected 0 references, got %d", len(refs))
	}
}

func TestExtractReferences_MultiplePackages(t *testing.T) {
	src := []byte(`package main

import (
	"fmt"
	"os"
	"github.com/spf13/cobra"
)

func main() {
	fmt.Println("hello")
	os.Exit(0)
	cobra.Command{}
}`)

	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	refs := ExtractReferences(tree, src, lang, "main.go")

	importRefs := filterByKind(refs, RefImport)
	if len(importRefs) < 3 {
		t.Errorf("expected at least 3 imports, got %d", len(importRefs))
	}

	importNames := map[string]bool{}
	for _, ref := range importRefs {
		importNames[ref.Name] = true
	}

	for _, expected := range []string{"fmt", "os", "github.com/spf13/cobra"} {
		if !importNames[expected] {
			t.Errorf("missing import: %s", expected)
		}
	}
}
