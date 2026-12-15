package main

import (
	"encoding/json"
	"testing"
)

func TestProductEntryItemCarriesProvenance(t *testing.T) {
	raw := []byte(`[
		{"id":"linked","upstream":"https://github.com/ryoku-dev/orbit","discord":"https://discord.gg/ryoku",
		 "author":"Creator","description":"Ported by Maintainer.","origin":"upstream"},
		{"id":"lone","upstream":"https://github.com/ryoku-dev/lone"}
	]`)
	var entries []ProductEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("decode registry entries: %v", err)
	}

	linked, err := productEntryItem("", "barstyles", entries[0])
	if err != nil {
		t.Fatalf("productEntryItem: %v", err)
	}
	if linked.Upstream != "https://github.com/ryoku-dev/orbit" {
		t.Errorf("upstream = %q, want the entry's own url", linked.Upstream)
	}
	if linked.Discord != "https://discord.gg/ryoku" {
		t.Errorf("discord = %q, want the entry's own invite", linked.Discord)
	}
	if linked.Author != "Creator" || linked.Description != "Ported by Maintainer." || linked.Origin != "upstream" {
		t.Errorf("lost credits: author %q, description %q, origin %q", linked.Author, linked.Description, linked.Origin)
	}

	lone, err := productEntryItem("", "barstyles", entries[1])
	if err != nil {
		t.Fatalf("productEntryItem: %v", err)
	}
	if lone.Upstream != "https://github.com/ryoku-dev/lone" {
		t.Errorf("upstream = %q, want the entry's own url", lone.Upstream)
	}
	if lone.Discord != "" {
		t.Errorf("discord = %q, want empty when the entry names none", lone.Discord)
	}
}
