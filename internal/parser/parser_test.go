package parser

import (
	"os"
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
		p.Parse(src)
	}
}

func BenchmarkParseMedium(b *testing.B) {
	src, _ := os.ReadFile("testdata/large_sample.go")
	p := CreateParser()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Parse(src)
	}
}

func BenchmarkExtractChunks(b *testing.B) {
	src, _ := os.ReadFile("testdata/large_sample.go")
	p := CreateParser()
	tree, _ := p.Parse(src)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ExtractChunks(tree, src, p.Lang())
	}
}
