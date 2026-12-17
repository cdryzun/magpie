package codexcat

import (
	"encoding/json"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// realLemonawa on X, #3843: a Codex app restarted while magpie had it
// taken over holds magpie's list, and when the account's allowance came
// back magpie set the model back to gpt-6.2-astra, which that list
// lacked, so the composer read "Custom". magpie's list has each of the
// account's own models under its bare slug too, hidden.
func TestWithBareSlugs(t *testing.T) {
	b := CatalogAt([]catalog.Model{
		{ID: "codex/gpt-6.2-astra", Name: "GPT-6.2 Astra"},
		{ID: "relay/claude-opus-5.5", Name: "Claude Opus 5.5"},
	}, "")
	out := WithBareSlugs(b)
	var l struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		t.Fatal(err)
	}
	slugs := map[string]map[string]any{}
	count := map[string]int{}
	for _, e := range l.Models {
		s, _ := e["slug"].(string)
		slugs[s] = e
		count[s]++
	}
	own, bare := slugs["codex/gpt-6.2-astra"], slugs["gpt-6.2-astra"]
	if own == nil || own["visibility"] != "list" {
		t.Fatalf("the account's model: %v\n%s", own, out)
	}
	if bare == nil {
		t.Fatalf("gpt-6.2-astra, the model the reset sets, is not in magpie's list:\n%s", out)
	}
	if bare["visibility"] != "hide" || bare["display_name"] != own["display_name"] {
		t.Errorf("not the account's entry, hidden: %v", bare)
	}
	if len(l.Models) != 3 || count["gpt-6.2-astra"] != 1 || slugs["claude-opus-5.5"] != nil {
		t.Errorf("want one twin, for the ChatGPT account's model alone: %v", count)
	}
	// written again, nothing more is added
	if again := WithBareSlugs(out); string(again) != string(out) {
		t.Errorf("a second pass changed the list:\n%s", again)
	}
	// a list with no ChatGPT model is handed back as it was
	plain := CatalogAt([]catalog.Model{{ID: "relay/claude-opus-5.5", Name: "Claude Opus 5.5"}}, "")
	if got := WithBareSlugs(plain); string(got) != string(plain) {
		t.Errorf("a list with no ChatGPT model changed:\n%s", got)
	}
}

// Cascaded Magpie gateways expose upstream ChatGPT models as <upstream>/codex/<slug>
// (#10487). WithBareSlugs should synthesize hidden bare twins for them too, while
// preferring direct codex/<slug> entries when both exist.
func TestWithBareSlugsCascaded(t *testing.T) {
	b := CatalogAt([]catalog.Model{
		{ID: "office/codex/gpt-5.6-luna", Name: "GPT-5.6 Luna · office"},
		{ID: "office/codex/gpt-6.2-astra", Name: "GPT-6.2 Astra · office"},
		{ID: "codex/gpt-6.2-astra", Name: "GPT-6.2 Astra"},
		{ID: "office/codex/nested/bad", Name: "Bad Nested"},
		{ID: "relay/claude-opus-5.5", Name: "Claude Opus 5.5"},
	}, "")
	out := WithBareSlugs(b)
	var l struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		t.Fatal(err)
	}
	slugs := map[string]map[string]any{}
	count := map[string]int{}
	for _, e := range l.Models {
		s, _ := e["slug"].(string)
		slugs[s] = e
		count[s]++
	}

	luna := slugs["gpt-5.6-luna"]
	if luna == nil || luna["visibility"] != "hide" {
		t.Fatalf("want hidden bare twin for office/codex/gpt-5.6-luna, got %v", luna)
	}
	if luna["display_name"] != slugs["office/codex/gpt-5.6-luna"]["display_name"] {
		t.Errorf("luna bare twin display_name=%v, want %v", luna["display_name"], slugs["office/codex/gpt-5.6-luna"]["display_name"])
	}

	astra := slugs["gpt-6.2-astra"]
	if astra == nil || astra["visibility"] != "hide" {
		t.Fatalf("want hidden bare twin for gpt-6.2-astra, got %v", astra)
	}
	if astra["display_name"] != slugs["codex/gpt-6.2-astra"]["display_name"] {
		t.Errorf("direct codex/ entry should take precedence over cascaded entry: got %v, want %v",
			astra["display_name"], slugs["codex/gpt-6.2-astra"]["display_name"])
	}

	if count["gpt-5.6-luna"] != 1 || count["gpt-6.2-astra"] != 1 {
		t.Errorf("unexpected bare twin counts: %v", count)
	}
	if slugs["bad"] != nil || slugs["nested/bad"] != nil || slugs["claude-opus-5.5"] != nil {
		t.Errorf("unexpected extra bare slugs: %v", count)
	}
	if again := WithBareSlugs(out); string(again) != string(out) {
		t.Errorf("a second pass changed the list:\n%s", again)
	}
}

// Codex queries bare "gpt-5.6-luna" internally during session_init even when
// model_catalog_json contains only third-party models (#10487). WithInternalSlugs
// ensures a hidden fallback entry exists without altering visible models.
func TestWithInternalSlugs(t *testing.T) {
	plain := CatalogAt([]catalog.Model{
		{ID: "agy/gemini-4-neon", Name: "Gemini 4 Neon"},
	}, "")
	out := WithInternalSlugs(plain)
	var l struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Models) != 2 {
		t.Fatalf("want 2 entries (1 visible + 1 hidden internal), got %d", len(l.Models))
	}
	var visible int
	var luna map[string]any
	for _, e := range l.Models {
		if e["visibility"] == "list" {
			visible++
		}
		if e["slug"] == "gpt-5.6-luna" {
			luna = e
		}
	}
	if visible != 1 {
		t.Errorf("visible model count=%d, want 1", visible)
	}
	if luna == nil || luna["visibility"] != "hide" {
		t.Fatalf("want hidden gpt-5.6-luna entry, got %v", luna)
	}
	if ok, _ := luna["supported_in_api"].(bool); !ok {
		t.Errorf("want supported_in_api=true on fallback entry, got %v", luna["supported_in_api"])
	}
	if s, _ := luna["base_instructions"].(string); s == "" {
		t.Errorf("want non-empty base_instructions on fallback entry")
	}
	for _, req := range needed {
		if req.optional {
			continue
		}
		v, ok := luna[req.key]
		if !ok || !req.reads(v) {
			t.Errorf("fallback entry missing or invalid required field %q: %v", req.key, v)
		}
	}

	// Idempotent on second pass.
	if again := WithInternalSlugs(out); string(again) != string(out) {
		t.Errorf("a second pass changed the list")
	}

	// When WithBareSlugs already provided gpt-5.6-luna, WithInternalSlugs is a no-op.
	cascaded := WithBareSlugs(CatalogAt([]catalog.Model{
		{ID: "office/codex/gpt-5.6-luna", Name: "GPT-5.6 Luna · office"},
	}, ""))
	if got := WithInternalSlugs(cascaded); string(got) != string(cascaded) {
		t.Errorf("WithInternalSlugs should be a no-op when gpt-5.6-luna already exists")
	}

	// Empty catalog and invalid JSON are returned untouched.
	empty := []byte(`{"models":[]}`)
	if got := WithInternalSlugs(empty); string(got) != string(empty) {
		t.Errorf("empty catalog should not be modified: %s", got)
	}
	bad := []byte(`not-json`)
	if got := WithInternalSlugs(bad); string(got) != string(bad) {
		t.Errorf("invalid JSON should be returned untouched: %s", got)
	}
}
