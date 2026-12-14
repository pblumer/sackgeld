package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/pblumer/sackgeld/internal/i18n"
	webassets "github.com/pblumer/sackgeld/web"
)

func TestTemplatesParse(t *testing.T) {
	s := &Server{}
	if err := s.parseTemplates(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"error", "welcome", "dashboard", "parent", "tx", "goal", "settings", "offline"} {
		if s.pages[name] == nil {
			t.Errorf("page %q missing", name)
		}
	}
}

// TestTemplateKeysExist checks that every static translation key used in
// templates and handlers exists in the catalogue.
func TestTemplateKeysExist(t *testing.T) {
	b, err := i18n.Load(mustSub(webassets.Locales, "locales"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`\b(?:T|N)\s+"([a-z][a-z0-9_.]*)"|"(?:Label|Hint)"\s+"([a-z][a-z0-9_.]*)"`)
	err = fs.WalkDir(webassets.Templates, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, _ := fs.ReadFile(webassets.Templates, path)
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			key := m[1] + m[2]
			if !strings.Contains(key, ".") {
				continue
			}
			if !b.Has("en", key) && !b.Has("en", key+"_other") {
				t.Errorf("%s: missing translation key %q", path, key)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range errKeys {
		if !b.Has("de-CH", e.key) {
			t.Errorf("missing error key %q", e.key)
		}
	}
}
