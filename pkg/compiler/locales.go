package compiler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
)

// readTranslations reads dir's locales/ files of fsys, as the app's text: each
// *.yml, *.yaml or *.json file a language named as the file is, its keys
// nested with dots (menu: file: File is menu.file), as rust-i18n's files have
// them. A directory the app does not have is no text.
func readTranslations(fsys fs.FS, dir string) (tsx.Translations, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	catalogs := tsx.Translations{}
	for _, entry := range entries {
		name := entry.Name()
		ext := strings.ToLower(path.Ext(name))
		if entry.IsDir() || (ext != ".yml" && ext != ".yaml" && ext != ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		texts := map[string]any{}
		if ext == ".json" {
			err = json.Unmarshal(data, &texts)
		} else {
			err = yaml.Unmarshal(data, &texts)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path.Join(dir, name), err)
		}
		lang := strings.TrimSuffix(name, path.Ext(name))
		catalogs[lang] = map[string]string{}
		flatten("", texts, catalogs[lang])
	}
	return catalogs, nil
}

// flatten writes each key of texts, its prefix's keys joined with dots, as its
// text.
func flatten(prefix string, texts map[string]any, out map[string]string) {
	for key, value := range texts {
		if prefix != "" {
			key = prefix + "." + key
		}
		switch v := value.(type) {
		case map[string]any:
			flatten(key, v, out)
		case nil:
			out[key] = ""
		case string:
			out[key] = v
		default:
			out[key] = fmt.Sprint(v)
		}
	}
}
