package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

//go:embed strokedata/stroke-counts.json
var embeddedStrokeCounts []byte

//go:embed strokedata/strokes.zip
var embeddedStrokesZip []byte

type StrokeCatalog struct {
	counts   map[rune]int
	zipBytes []byte
	zipRead  *zip.Reader
	files    map[string]*zip.File
}

var (
	defaultCatalogOnce sync.Once
	defaultCatalogInst *StrokeCatalog
)

func DefaultStrokeCatalog() *StrokeCatalog {
	defaultCatalogOnce.Do(func() {
		cat, err := NewStrokeCatalog(embeddedStrokeCounts, embeddedStrokesZip)
		if err != nil {
			cat = &StrokeCatalog{
				counts: map[rune]int{},
				files:  map[string]*zip.File{},
			}
		}
		defaultCatalogInst = cat
	})
	return defaultCatalogInst
}

func NewStrokeCatalog(countsJSON []byte, zipData []byte) (*StrokeCatalog, error) {
	rawCounts := make(map[string]int)
	if len(bytes.TrimSpace(countsJSON)) > 0 {
		if err := json.Unmarshal(countsJSON, &rawCounts); err != nil {
			return nil, fmt.Errorf("parse stroke-counts.json: %w", err)
		}
	}
	counts := make(map[rune]int, len(rawCounts))
	for k, v := range rawCounts {
		r, size := utf8.DecodeRuneInString(k)
		if r == utf8.RuneError || size != len(k) {
			continue
		}
		if v > 0 {
			counts[r] = v
		}
	}

	cat := &StrokeCatalog{
		counts:   counts,
		zipBytes: zipData,
		files:    make(map[string]*zip.File),
	}
	if len(zipData) > 0 {
		zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
		if err != nil {
			return nil, fmt.Errorf("open strokes.zip: %w", err)
		}
		cat.zipRead = zr
		for _, f := range zr.File {
			cat.files[strings.ToLower(f.Name)] = f
		}
	}
	return cat, nil
}

func (c *StrokeCatalog) Count() int {
	if c == nil {
		return 0
	}
	return len(c.counts)
}

func (c *StrokeCatalog) StrokeCount(r rune) (int, bool) {
	if c == nil {
		return 0, false
	}
	n, ok := c.counts[r]
	return n, ok
}

func (c *StrokeCatalog) GetCharJSON(ch string) ([]byte, bool) {
	if c == nil || len(c.files) == 0 {
		return nil, false
	}
	r, size := utf8.DecodeRuneInString(strings.TrimSpace(ch))
	if r == utf8.RuneError || size == 0 {
		return nil, false
	}
	name := strconv.FormatInt(int64(r), 16) + ".json"
	f, ok := c.files[strings.ToLower(name)]
	if !ok {
		return nil, false
	}
	// zip.File.Open creates an independent reader over zip.Reader, safe for concurrent reads
	rc, err := f.Open()
	if err != nil {
		return nil, false
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 512*1024))
	if err != nil {
		return nil, false
	}
	return data, true
}
