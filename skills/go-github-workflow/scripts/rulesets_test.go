package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPolicy() policy {
	reviews := 1
	return policy{
		Profile: "hardened", Branch: "trunk", Reviews: &reviews,
		Checks:  []check{{"Go gate", 77}, {"Review", 88}},
		Creator: actor{"Integration", 88, "always"},
		Tags:    []string{"refs/tags/v*", "refs/tags/release/*"},
	}
}

func TestVerifySnapshot(t *testing.T) {
	for _, name := range []string{"default", "tag-create", "tag-lock"} {
		t.Run(name, func(t *testing.T) {
			want, err := testPolicy().render(name)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "snapshot.json")
			if err := os.WriteFile(file, raw, 0600); err != nil {
				t.Fatal(err)
			}
			var got ruleset
			if err := load(file, &got, false); err != nil {
				t.Fatal(err)
			}
			if err := verify(want, got); err != nil {
				t.Fatal(err)
			}
			checkDrift := func(field string) {
				t.Helper()
				err := verify(want, got)
				if err == nil || !strings.Contains(err.Error(), field) {
					t.Errorf("verify() error = %v, want drift in %s", err, field)
				}
			}
			got.Enforcement = "evaluate"
			checkDrift("enforcement")
			got.Enforcement = "active"
			got.Conditions.Ref.Exclude = []string{"refs/tags/v*"}
			checkDrift("exclusions")
			got.Conditions.Ref.Exclude = []string{}
			old := got.Bypass
			got.Bypass = nil
			checkDrift("bypass")
			got.Bypass = append(old, actor{"Team", 11, "always"})
			checkDrift("bypass")
			got.Bypass = old
			switch name {
			case "default":
				got.Rules = got.Rules[:len(got.Rules)-1]
				checkDrift("required_signatures")
				got.Rules = append(got.Rules, rule{Type: "required_signatures"})
				got.Rules[3].Params["required_status_checks"] = []check{{"Go gate", 78}, {"Review", 88}}
				checkDrift("required_status_checks")
			case "tag-lock":
				got.Rules[1].Params["update_allows_fetch_and_merge"] = true
				checkDrift("update_allows_fetch_and_merge")
			case "tag-create":
				got.Bypass[0].ID++
				checkDrift("bypass")
			}
		})
	}
}

func TestInvalidBaseline(t *testing.T) {
	p := testPolicy()
	p.Creator.Type = "Team"
	if _, err := p.render("tag-create"); err == nil || !strings.Contains(err.Error(), "Integration") {
		t.Errorf("hardened with Team = %v, want Integration restriction", err)
	}
	p.Profile = "standard"
	if _, err := p.render("tag-create"); err != nil {
		t.Fatal(err)
	}
	p.Checks = nil
	if _, err := p.render("default"); err == nil || !strings.Contains(err.Error(), "observed checks") {
		t.Errorf("no checks = %v, want missing checks", err)
	}
	p.Checks = []check{{"Go gate", 0}}
	if _, err := p.render("default"); err == nil || !strings.Contains(err.Error(), "app ID") {
		t.Errorf("unbound check = %v, want missing app ID", err)
	}
}
