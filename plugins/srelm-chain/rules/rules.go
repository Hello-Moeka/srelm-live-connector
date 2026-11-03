package rules

import (
	"encoding/json"
	"fmt"
	"os"

	"lockchain-base/internal/eventrules"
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
	if err := json.Unmarshal(b, &doc); err != nil {
		return eventrules.Document{}, err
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

// Save persists doc as indented JSON.
func Save(path string, doc eventrules.Document) error {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}
