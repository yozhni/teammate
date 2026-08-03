package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

// Parser defines the interface for parsing source code into ASTs.
type Parser interface {
	Parse(src []byte) (*gts.Tree, error)
	ParseIncremental(oldTree *gts.Tree, src []byte) (*gts.Tree, error)
	ParseFileAuto(path string) (*gts.Tree, []byte, *gts.Language, error)
}

// ParserImpl implements the Parser interface and manages language-specific parsers.
type ParserImpl struct {
	parser  *gts.Parser
	lang    *gts.Language
	config  *Config
	parsers map[string]*gts.Parser
}

// CreateParser creates a new ParserImpl with default configuration and Go language support.
func CreateParser() *ParserImpl {
	return CreateParserWithConfig(DefaultConfig())
}

// CreateParserWithConfig creates a new ParserImpl with the given configuration.
func CreateParserWithConfig(cfg *Config) *ParserImpl {
	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	parsers := make(map[string]*gts.Parser)
	parsers[".go"] = parser
	return &ParserImpl{parser: parser, lang: lang, config: cfg, parsers: parsers}
}

// DetectLanguage returns the tree-sitter language for the given filename extension.
func DetectLanguage(filename string) (*gts.Language, error) {
	entry := grammars.DetectLanguage(filename)
	if entry == nil {
		return nil, fmt.Errorf("unsupported language for %s", filename)
	}
	return entry.Language(), nil
}

// ValidatePath cleans and validates the given file path, rejecting paths with ".." components.
func ValidatePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("invalid path")
	}
	cleaned := filepath.Clean(abs)
	if strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("path contains .. component")
	}
	return cleaned, nil
}

// ReadFileSafe reads the file at path if it exists and does not exceed maxSize bytes.
func ReadFileSafe(path string, maxSize int) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("file not found")
	}
	if info.Size() > int64(maxSize) {
		return nil, fmt.Errorf("file too large: %d bytes (max %d)", info.Size(), maxSize)
	}
	return os.ReadFile(path)
}

// Parse parses the source code and returns the resulting AST tree.
func (p *ParserImpl) Parse(src []byte) (*gts.Tree, error) {
	tree, err := p.parser.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}
	return tree, nil
}

// ParseFile reads and parses the file at the given path, returning the AST tree and source bytes.
func (p *ParserImpl) ParseFile(path string) (*gts.Tree, []byte, error) {
	src, err := ReadFileSafe(path, p.config.MaxFileSize)
	if err != nil {
		return nil, nil, err
	}
	tree, err := p.Parse(src)
	if err != nil {
		return nil, nil, err
	}
	return tree, src, nil
}

// ParseFileAuto validates the path, detects the language, and parses the file automatically.
func (p *ParserImpl) ParseFileAuto(path string) (*gts.Tree, []byte, *gts.Language, error) {
	cleanPath, err := ValidatePath(path)
	if err != nil {
		return nil, nil, nil, err
	}
	lang, err := DetectLanguage(cleanPath)
	if err != nil {
		return nil, nil, nil, err
	}
	src, err := ReadFileSafe(cleanPath, p.config.MaxFileSize)
	if err != nil {
		return nil, nil, nil, err
	}
	ext := filepath.Ext(cleanPath)
	parser := p.parserForExt(ext, lang)
	tree, err := parser.Parse(src)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse error: %w", err)
	}
	return tree, src, lang, nil
}

func (p *ParserImpl) parserForExt(ext string, lang *gts.Language) *gts.Parser {
	if cached, ok := p.parsers[ext]; ok {
		return cached
	}
	parser := gts.NewParser(lang)
	p.parsers[ext] = parser
	return parser
}

// ParseIncremental performs an incremental parse using the old tree for efficiency.
func (p *ParserImpl) ParseIncremental(oldTree *gts.Tree, src []byte) (*gts.Tree, error) {
	tree, err := p.parser.ParseIncremental(src, oldTree)
	if err != nil {
		return nil, fmt.Errorf("incremental parse error: %w", err)
	}
	return tree, nil
}

// Lang returns the primary language supported by this parser.
func (p *ParserImpl) Lang() *gts.Language {
	return p.lang
}
