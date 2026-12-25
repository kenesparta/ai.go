// Command waves reads the two feature tables from a Go PRD on stdin.
// It prints the dependency order and execution waves without changing the PRD.
package main

import (
	"bufio"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

var featureID = regexp.MustCompile(`^FR-[0-9]{4}$`)

type feature struct {
	priority string
	deps     []string
}

// readTables accepts the two fixed table headers in assets/prd.md.
// Reject incomplete or ambiguous inputs instead of ordering only part of a PRD.
func readTables(r io.Reader) (map[string]feature, error) {
	declared := make(map[string]bool)
	graph := make(map[string]feature)
	scanner := bufio.NewScanner(r)
	var table string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "|") {
			table = ""
			continue
		}
		cells := strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch strings.Join(cells, "|") {
		case "Feature|Capability|Source stories":
			table = "summary"
			continue
		case "Order|Feature|Priority|Dependencies":
			table = "dependencies"
			continue
		}
		if table == "" || strings.Trim(line, "|-: \t") == "" {
			continue
		}
		if table == "summary" {
			id := cells[0]
			if !featureID.MatchString(id) || declared[id] {
				return nil, fmt.Errorf("invalid or duplicate summary feature %q", id)
			}
			declared[id] = true
			continue
		}
		if len(cells) != 4 || !featureID.MatchString(cells[1]) {
			return nil, errors.New("use four dependency columns with a plain FR-NNNN in the second")
		}
		id, priority := cells[1], cells[2]
		if _, ok := graph[id]; ok {
			return nil, fmt.Errorf("duplicate dependency row for %s", id)
		}
		if priority != "1" && priority != "2" && priority != "3" {
			return nil, fmt.Errorf("%s needs priority 1, 2 or 3", id)
		}
		f := feature{priority: priority}
		if cells[3] != "None" {
			for _, raw := range strings.Split(cells[3], ",") {
				dep := strings.TrimSpace(raw)
				if !featureID.MatchString(dep) || dep == id || slices.Contains(f.deps, dep) {
					return nil, fmt.Errorf("%s has invalid or repeated dependency %q", id, dep)
				}
				f.deps = append(f.deps, dep)
			}
		}
		graph[id] = f
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read PRD: %w", err)
	}
	if len(declared) == 0 || len(graph) == 0 {
		return nil, errors.New("supply the populated summary and dependency tables from assets/prd.md")
	}
	for _, id := range slices.Sorted(maps.Keys(declared)) {
		if _, ok := graph[id]; !ok {
			return nil, fmt.Errorf("%s is missing its dependency row", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(graph)) {
		if !declared[id] {
			return nil, fmt.Errorf("%s is missing from the feature summary", id)
		}
		for _, dep := range graph[id].deps {
			if !declared[dep] {
				return nil, fmt.Errorf("%s depends on unknown feature %s", id, dep)
			}
		}
	}
	return graph, nil
}

func schedule(r io.Reader) (string, error) {
	graph, err := readTables(r)
	if err != nil {
		return "", err
	}
	pending := slices.Sorted(maps.Keys(graph))
	assigned := make(map[string]int)
	var order []string
	var waves [][]string
selectFeature:
	for len(pending) > 0 {
		// Recompute the lowest ready ID after each addition, even within a wave.
	next:
		for i, id := range pending {
			wave := 1
			for _, dep := range graph[id].deps {
				if assigned[dep] == 0 {
					continue next
				}
				wave = max(wave, assigned[dep]+1)
			}
			assigned[id] = wave
			if wave > len(waves) {
				waves = append(waves, nil)
			}
			waves[wave-1] = append(waves[wave-1], id)
			order = append(order, id)
			pending = slices.Delete(pending, i, i+1)
			continue selectFeature
		}
		return "", fmt.Errorf("dependency cycle blocks %s", strings.Join(pending, ", "))
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Dependency order — %s\n", strings.Join(order, ", "))
	for i, wave := range waves {
		slices.SortFunc(wave, func(a, b string) int {
			return cmp.Or(cmp.Compare(graph[a].priority, graph[b].priority), cmp.Compare(a, b))
		})
		fmt.Fprintf(&out, "- Wave %d — %s\n", i+1, strings.Join(wave, ", "))
	}
	return out.String(), nil
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: go run scripts/waves.go < PRD.md")
		fmt.Fprintln(os.Stderr, "Read the summary and dependency tables from assets/prd.md. Use plain feature IDs.")
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	result, err := schedule(os.Stdin)
	if err == nil {
		_, err = io.WriteString(os.Stdout, result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
