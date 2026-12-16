package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"srelm-chain/internal/eventrules"
	"srelm-chain/internal/fsutil"
)

// Default returns an empty current-format rule document. Release builds do not
// ship with any trigger rules; users create rules through the visual editor.
func Default() eventrules.Document {
	return eventrules.Document{
		SchemaVersion: eventrules.SchemaVersion,
		Rules:         []eventrules.Rule{},
	}
}

// Load reads a rule document from path.
// File-not-found returns Default() with nil error so callers may persist it.
// Any other read/parse/validation failure returns an error and no document;
// callers must fall back to Default() without overwriting the existing file.
func Load(path string) (eventrules.Document, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return eventrules.Document{}, err
	}
	var doc eventrules.Document
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return eventrules.Document{}, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return eventrules.Document{}, fmt.Errorf("规则文件包含多余的 JSON 内容")
		}
		return eventrules.Document{}, fmt.Errorf("规则文件尾部 JSON 无效: %w", err)
	}
	if doc.SchemaVersion != eventrules.SchemaVersion {
		return eventrules.Document{}, fmt.Errorf("unsupported rules schemaVersion %d", doc.SchemaVersion)
	}
	if errs := eventrules.ValidateDocument(doc); len(errs) > 0 {
		return eventrules.Document{}, errs[0]
	}
	if doc.Rules == nil {
		doc.Rules = []eventrules.Rule{}
	}
	return doc, nil
}

// Save persists doc as indented JSON atomically.
func Save(path string, doc eventrules.Document) error {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, append(b, '\n'), 0600)
}
