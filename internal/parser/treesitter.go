package parser

import (
	"fmt"
	"os"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

type Parser struct {
	parser *gts.Parser
	lang   *gts.Language
}

func New() *Parser {
	lang := grammars.GoLanguage()
	parser := gts.NewParser(lang)
	return &Parser{parser: parser, lang: lang}
}

func NewForLanguage(lang *gts.Language) *Parser {
	parser := gts.NewParser(lang)
	return &Parser{parser: parser, lang: lang}
}

func DetectLanguage(filename string) (*gts.Language, error) {
	entry := grammars.DetectLanguage(filename)
	if entry == nil {
		return nil, fmt.Errorf("unsupported language for %s", filename)
	}
	return entry.Language(), nil
}

func (p *Parser) Parse(src []byte) (*gts.Tree, error) {
	tree, err := p.parser.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}
	return tree, nil
}

func (p *Parser) ParseFile(path string) (*gts.Tree, []byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	tree, err := p.Parse(src)
	if err != nil {
		return nil, nil, err
	}
	return tree, src, nil
}

func (p *Parser) ParseFileAuto(path string) (*gts.Tree, []byte, *gts.Language, error) {
	lang, err := DetectLanguage(path)
	if err != nil {
		return nil, nil, nil, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	parser := gts.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse error: %w", err)
	}
	return tree, src, lang, nil
}

func (p *Parser) ParseIncremental(oldTree *gts.Tree, src []byte) (*gts.Tree, error) {
	tree, err := p.parser.ParseIncremental(src, oldTree)
	if err != nil {
		return nil, fmt.Errorf("incremental parse error: %w", err)
	}
	return tree, nil
}

func (p *Parser) Lang() *gts.Language {
	return p.lang
}
