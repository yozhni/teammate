package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkParseSmall(b *testing.B) {
	src := []byte(`package main

func main() {
	println("hello")
}
`)

	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Parse(src) //nolint:errcheck // benchmarks measure parse timing only
	}
}

func BenchmarkParseMedium(b *testing.B) {
	src, err := os.ReadFile("testdata/large_sample.go")
	if err != nil {
		b.Fatal(err)
	}
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Parse(src) //nolint:errcheck // benchmarks measure parse timing only
	}
}

func BenchmarkParseLarge(b *testing.B) {
	src, err := os.ReadFile("testdata/large_real.go")
	if err != nil {
		b.Fatal(err)
	}
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Parse(src) //nolint:errcheck // benchmarks measure parse timing only
	}
}

func BenchmarkExtractChunks(b *testing.B) {
	src, err := os.ReadFile("testdata/large_sample.go")
	if err != nil {
		b.Fatal(err)
	}
	p := CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ExtractChunks(tree, src, p.Lang())
	}
}

func BenchmarkExtractReferences(b *testing.B) {
	src, err := os.ReadFile("testdata/large_sample.go")
	if err != nil {
		b.Fatal(err)
	}
	p := CreateParser()
	tree, err := p.Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ExtractReferences(tree, src, p.Lang(), "bench.go")
	}
}

func BenchmarkParsePython(b *testing.B) {
	path := filepath.Join("testdata", "large_python.py")
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.ParseFileAuto(path) //nolint:errcheck // benchmarks measure parse timing only
	}
}

func BenchmarkParseJavaScript(b *testing.B) {
	path := filepath.Join("testdata", "large_javascript.js")
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.ParseFileAuto(path) //nolint:errcheck // benchmarks measure parse timing only
	}
}

func BenchmarkParseTypeScript(b *testing.B) {
	path := filepath.Join("testdata", "large_typescript.ts")
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.ParseFileAuto(path) //nolint:errcheck // benchmarks measure parse timing only
	}
}
