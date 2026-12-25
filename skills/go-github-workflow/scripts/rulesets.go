// Command rulesets renders or verifies selected GitHub repository rulesets offline.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

type check struct {
	Context string `json:"context"`
	App     int64  `json:"integration_id"`
}

type actor struct {
	Type   string `json:"actor_type"`
	ID     int64  `json:"actor_id"`
	Bypass string `json:"bypass_mode"`
}

type policy struct {
	Profile string   `json:"profile"`
	Branch  string   `json:"branch"`
	Reviews *int     `json:"reviews"`
	Checks  []check  `json:"checks"`
	Tags    []string `json:"tags"`
	Creator actor    `json:"creator"`
}

type refs struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type rule struct {
	Type   string         `json:"type"`
	Params map[string]any `json:"parameters,omitempty"`
}

type ruleset struct {
	Name        string `json:"name"`
	Target      string `json:"target"`
	Enforcement string `json:"enforcement"`
	Conditions  struct {
		Ref refs `json:"ref_name"`
	} `json:"conditions"`
	Bypass []actor `json:"bypass_actors"`
	Rules  []rule  `json:"rules"`
}

func (p policy) render(name string) (ruleset, error) {
	s := ruleset{Name: name, Enforcement: "active", Bypass: []actor{}}
	hardened := p.Profile == "hardened"
	if !hardened && p.Profile != "standard" {
		return s, errors.New("choose standard or hardened")
	}
	switch name {
	case "default":
		if p.Branch == "" || strings.ContainsAny(p.Branch, " *?[~:^") || strings.HasPrefix(p.Branch, "refs/") || len(p.Checks) == 0 {
			return s, errors.New("supply the exact branch name and observed checks")
		}
		names := make(map[string]bool)
		for _, c := range p.Checks {
			if c.App <= 0 || c.Context == "" || strings.TrimSpace(c.Context) != c.Context || names[c.Context] {
				return s, errors.New("bind each distinct check name to a positive app ID")
			}
			names[c.Context] = true
		}
		if p.Reviews == nil || *p.Reviews < 0 || *p.Reviews > 10 || (hardened && *p.Reviews < 1) {
			return s, errors.New("set reviews from 0 to 10, at least 1 for hardened")
		}
		s.Target = "branch"
		s.Conditions.Ref = refs{[]string{"refs/heads/" + p.Branch}, []string{}}
		s.Rules = []rule{
			{Type: "deletion"}, {Type: "non_fast_forward"},
			{"pull_request", map[string]any{
				"dismiss_stale_reviews_on_push":     true,
				"required_review_thread_resolution": true,
				"required_approving_review_count":   *p.Reviews,
				"require_code_owner_review":         hardened,
				"require_last_push_approval":        hardened,
			}},
			{"required_status_checks", map[string]any{
				"strict_required_status_checks_policy": true,
				"required_status_checks":               p.Checks,
			}},
		}
	case "tag-create", "tag-lock":
		if len(p.Tags) == 0 {
			return s, errors.New("supply at least one release tag pattern")
		}
		for _, tag := range p.Tags {
			if !strings.HasPrefix(tag, "refs/tags/") || len(tag) == len("refs/tags/") || strings.ContainsAny(tag, " \t\r\n") {
				return s, errors.New("use full refs/tags/ patterns")
			}
		}
		s.Target = "tag"
		s.Conditions.Ref = refs{p.Tags, []string{}}
		if name == "tag-create" {
			a := p.Creator
			valid := a.Type == "Integration" || (!hardened && (a.Type == "Team" || a.Type == "RepositoryRole"))
			if !valid || a.ID <= 0 || a.Bypass != "always" {
				return s, errors.New("supply one approved creator with always bypass, Integration only for hardened")
			}
			s.Bypass = []actor{a}
			s.Rules = []rule{{Type: "creation"}}
		} else {
			s.Rules = []rule{{Type: "deletion"}, {"update", map[string]any{"update_allows_fetch_and_merge": false}}}
		}
	default:
		return s, errors.New("select default, tag-create or tag-lock")
	}
	if hardened && name != "tag-create" {
		s.Rules = append(s.Rules, rule{Type: "required_signatures"})
	}
	return s, nil
}

// Compare only reviewed fields. Extra rules can be stricter and need human review.
func verify(want, got ruleset) error {
	if got.Enforcement != "active" || got.Target != want.Target {
		return errors.New("check active enforcement and target")
	}
	ref := got.Conditions.Ref
	if ref.Exclude == nil || len(ref.Exclude) != 0 || !slices.Equal(ref.Include, want.Conditions.Ref.Include) {
		return errors.New("compare ref coverage, ordering and exclusions")
	}
	if got.Bypass == nil || !slices.Equal(got.Bypass, want.Bypass) {
		return errors.New("inspect missing or unexpected bypass grants")
	}
	actual := make(map[string]rule)
	for _, r := range got.Rules {
		if _, ok := actual[r.Type]; ok {
			return fmt.Errorf("duplicate rule %q", r.Type)
		}
		actual[r.Type] = r
	}
	for _, r := range want.Rules {
		found, ok := actual[r.Type]
		if !ok {
			return fmt.Errorf("missing rule %s", r.Type)
		}
		for key, expected := range r.Params {
			a, err := json.Marshal(expected)
			if err != nil {
				return err
			}
			b, err := json.Marshal(found.Params[key])
			if err != nil {
				return err
			}
			if !bytes.Equal(a, b) {
				return fmt.Errorf("review %s.%s, including list order and stricter settings", r.Type, key)
			}
		}
	}
	return nil
}

func load(path string, dst any, strict bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(raw) > limit {
		return errors.New("expected a single ruleset or policy under one MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("expected one JSON document")
	}
	return nil
}

func run() error {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: rulesets default|tag-create|tag-lock POLICY.json [SNAPSHOT.json]\nRender one proposed policy to stdout, or compare its reviewed fields with a saved GitHub ruleset detail. No network or writes.")
	}
	flag.Parse()
	if flag.NArg() < 2 || flag.NArg() > 3 {
		flag.Usage()
		return errors.New("check arguments")
	}
	var p policy
	if err := load(flag.Arg(1), &p, true); err != nil {
		return err
	}
	want, err := p.render(flag.Arg(0))
	if err != nil {
		return err
	}
	if flag.NArg() == 2 {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(want)
	}
	var got ruleset
	if err := load(flag.Arg(2), &got, false); err != nil {
		return err
	}
	if err := verify(want, got); err != nil {
		return err
	}
	fmt.Println("Reviewed fields match this snapshot. Check other rules and live enforcement separately.")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
