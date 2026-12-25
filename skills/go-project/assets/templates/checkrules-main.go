package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Finding describes one deterministic architecture or hygiene rule violation.
type Finding struct {
	Rule string
	Path string
	Line int
	Msg  string
}

func (f Finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d [%s] %s", f.Path, f.Line, f.Rule, f.Msg)
	}
	return fmt.Sprintf("%s [%s] %s", f.Path, f.Rule, f.Msg)
}

var (
	grabBagNames = map[string]bool{
		"utils": true, "util": true, "helpers": true, "helper": true,
		"common": true, "types": true, "misc": true, "models": true,
	}
	forbiddenMarkerRe = regexp.MustCompile(`\b(TODO|FIXME|HACK|XXX|WORKAROUND|NOCOMMIT)\b`)
	bareNolintRe      = regexp.MustCompile(`^//nolint(\s*$|\s*//)`)
	rawTsQueryRe      = regexp.MustCompile(`(?i)\bto_tsquery\s*\(`)
	bareTimestampRe   = regexp.MustCompile(`(?i)\btimestamp(\s+without\s+time\s+zone)?\b`)
	secretHeaderRe    = regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`)
	tokenPrefixRe     = regexp.MustCompile(`\b(ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|sk_live_[A-Za-z0-9]{16,})\b`)
	infrastructure    = []string{
		"net/http", "encoding/json", "database/sql", "os", "golang.org/x/crypto",
		"github.com/jackc/pgx", "github.com/spf13/cobra", "github.com/wailsapp/wails",
	}
)

func main() {
	root := flag.String("root", ".", "module root directory")
	base := flag.String("base", "", "optional git base ref to verify applied migrations were not edited")
	flag.Parse()

	findings, err := RunChecks(context.Background(), *root, *base)
	if err != nil {
		fmt.Fprintf(os.Stderr, "checkrules error: %v\n", err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Fprintln(os.Stderr, f.String())
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
}

// RunChecks executes layout, import-graph, AST, comment, SQL, migration and secret checks on root.
func RunChecks(ctx context.Context, root, baseRef string) ([]Finding, error) {
	modPath, err := readModulePath(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	var findings []Finding
	findings = append(findings, checkLayoutAndDocs(root)...)
	goFindings, err := checkGoSources(root, modPath)
	if err != nil {
		return nil, err
	}
	findings = append(findings, goFindings...)
	sqlFindings, err := checkSQLAndSecrets(root)
	if err != nil {
		return nil, err
	}
	findings = append(findings, sqlFindings...)
	if baseRef != "" {
		migFindings, err := checkAppliedMigrations(ctx, root, baseRef)
		if err != nil {
			return nil, err
		}
		findings = append(findings, migFindings...)
	}
	return findings, nil
}

func readModulePath(goModPath string) (string, error) {
	f, err := os.Open(goModPath) //nolint:gosec // local workspace go.mod check
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("module directive not found in %s", goModPath)
}

type discoveredBC struct {
	name string
	rel  string
}

func checkLayoutAndDocs(root string) []Finding {
	var findings []Finding
	if info, err := os.Stat(filepath.Join(root, "pkg")); err == nil && info.IsDir() {
		findings = append(findings, Finding{
			Rule: "BP-16",
			Path: "pkg",
			Msg:  "avoid pkg/ grab-bag directory; place private packages under internal/",
		})
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if rel == "." || rel == ".git" || strings.Contains(rel, "node_modules") {
			if d.IsDir() && (rel == ".git" || strings.Contains(rel, "node_modules")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if grabBagNames[strings.ToLower(d.Name())] && strings.HasPrefix(rel, "internal/") {
				findings = append(findings, Finding{
					Rule: "BP-16",
					Path: rel,
					Msg:  "rename grab-bag package after its domain role or primary type",
				})
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") && !allowedMarkdown(rel) {
			findings = append(findings, Finding{
				Rule: "PRJ-10",
				Path: rel,
				Msg:  "unsolicited markdown file outside the allowed docs paths",
			})
		}
		return nil
	})

	// Check each bounded context has Go source files in domain/ and docs/domain/<bc>.md (PRJ-07, PRJ-14).
	for _, bc := range discoverBoundedContexts(root) {
		domainDir := filepath.Join(root, filepath.FromSlash(bc.rel), "domain")
		if !dirHasGoFile(domainDir) {
			findings = append(findings, Finding{
				Rule: "PRJ-07",
				Path: bc.rel + "/domain",
				Msg:  fmt.Sprintf("bounded context %q domain package has no Go files", bc.name),
			})
		}
		domainDoc := filepath.Join(root, "docs", "domain", bc.name+".md")
		if _, err := os.Stat(domainDoc); err != nil {
			findings = append(findings, Finding{
				Rule: "PRJ-14",
				Path: filepath.ToSlash(filepath.Join("docs", "domain", bc.name+".md")),
				Msg:  fmt.Sprintf("bounded context %q is missing docs/domain/%s.md", bc.name, bc.name),
			})
		}
	}
	for _, app := range []string{"api", "worker", "cli", "desktop"} {
		appDir := filepath.Join(root, "internal", app)
		if info, err := os.Stat(appDir); err == nil && info.IsDir() && !treeHasGoFile(appDir) {
			findings = append(findings, Finding{
				Rule: "PRJ-07",
				Path: "internal/" + app,
				Msg:  fmt.Sprintf("app package internal/%s has no Go files", app),
			})
		}
	}
	return findings
}

func dirHasGoFile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			return true
		}
	}
	return false
}

func treeHasGoFile(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func allowedMarkdown(rel string) bool {
	switch rel {
	case "README.md", "AGENTS.md", "CLAUDE.md", "CHANGELOG.md", ".github/pull_request_template.md", "docs/architecture.md", "docs/security/policy.md":
		return true
	}
	for _, prefix := range []string{
		"docs/domain/", "docs/plans/", "docs/security/units/",
		"docs/security/cases/", "docs/security/reports/", ".agents/skills/",
	} {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func discoverBoundedContexts(root string) []discoveredBC {
	var bcs []discoveredBC
	internalDir := filepath.Join(root, "internal")
	entries, err := os.ReadDir(internalDir)
	if err != nil {
		return nil
	}
	appOrKernel := map[string]bool{"sharedkernel": true, "api": true, "worker": true, "cli": true, "desktop": true}
	for _, e := range entries {
		if !e.IsDir() || appOrKernel[e.Name()] {
			continue
		}
		if _, err := os.Stat(filepath.Join(internalDir, e.Name(), "domain")); err == nil {
			bcs = append(bcs, discoveredBC{name: e.Name(), rel: "internal/" + e.Name()})
			continue
		}
		subEntries, err := os.ReadDir(filepath.Join(internalDir, e.Name()))
		if err != nil {
			continue
		}
		for _, sub := range subEntries {
			if sub.IsDir() {
				if _, err := os.Stat(filepath.Join(internalDir, e.Name(), sub.Name(), "domain")); err == nil {
					bcs = append(bcs, discoveredBC{name: sub.Name(), rel: "internal/" + e.Name() + "/" + sub.Name()})
				}
			}
		}
	}
	slices.SortFunc(bcs, func(a, b discoveredBC) int {
		return strings.Compare(a.rel, b.rel)
	})
	return bcs
}

func checkGoSources(root, modPath string) ([]Finding, error) {
	var findings []Finding
	fset := token.NewFileSet()
	bcs := discoverBoundedContexts(root)

	type statusInfo struct {
		bc   string
		name string
		cnt  int
		file string
	}
	var statuses []statusInfo
	bcTestText := make(map[string]string)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.Contains(rel, "node_modules") {
			return nil
		}
		src, err := os.ReadFile(path) //nolint:gosec // workspace source inspection
		if err != nil {
			return err
		}
		isTest := strings.HasSuffix(rel, "_test.go")

		// Lexer-aware comment and directive scan (BP-20, BP-31).
		findings = append(findings, scanComments(rel, src)...)

		if isTest {
			for _, bc := range bcs {
				if strings.HasPrefix(rel, bc.rel+"/") {
					bcTestText[bc.rel] += string(src)
				}
			}
			return nil
		}

		file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}

		if strings.HasPrefix(rel, "internal/") && grabBagNames[strings.TrimSuffix(filepath.Base(rel), ".go")] {
			findings = append(findings, Finding{
				Rule: "BP-16",
				Path: rel,
				Msg:  "avoid grab-bag source filename; name file after its primary type or role",
			})
		}

		findings = append(findings, checkImports(fset, file, rel, modPath)...)
		findings = append(findings, checkAST(fset, file, rel)...)

		// Track >=3-state *Status enums in BC domain packages (DOM-21, BP-28).
		for _, bc := range bcs {
			if strings.HasPrefix(rel, bc.rel+"/domain/") {
				counts := countStatusConstants(file)
				for typeName, cnt := range counts {
					if cnt >= 3 {
						statuses = append(statuses, statusInfo{bc: bc.rel, name: typeName, cnt: cnt, file: rel})
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, st := range statuses {
		if !strings.Contains(bcTestText[st.bc], st.name) {
			findings = append(findings, Finding{
				Rule: "DOM-21",
				Path: st.file,
				Msg:  fmt.Sprintf("%d-state %s must be covered by a state-machine test in %s tests (BP-28)", st.cnt, st.name, st.bc),
			})
		}
	}
	return findings, nil
}

func scanComments(rel string, src []byte) []Finding {
	var findings []Finding
	if strings.HasPrefix(rel, "tools/checkrules/") {
		return nil
	}
	var sc scanner.Scanner
	fset := token.NewFileSet()
	file := fset.AddFile(rel, fset.Base(), len(src))
	sc.Init(file, src, nil, scanner.ScanComments)
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		line := fset.Position(pos).Line
		if forbiddenMarkerRe.MatchString(lit) {
			findings = append(findings, Finding{
				Rule: "BP-31",
				Path: rel,
				Line: line,
				Msg:  "remove TODO/FIXME/HACK/WORKAROUND comment; fix the cause or track it outside code",
			})
		}
		if bareNolintRe.MatchString(strings.TrimSpace(lit)) {
			findings = append(findings, Finding{
				Rule: "BP-20",
				Path: rel,
				Line: line,
				Msg:  "replace bare //nolint with //nolint:<linter> // <reason>",
			})
		}
	}
	return findings
}

// under matches a package and its descendants, never a sibling with the same prefix.
func under(pkg, root string) bool {
	return pkg == root || strings.HasPrefix(pkg, root+"/")
}

// coreImport checks the first edge out of a core package. Local intermediaries
// outside the owning context would otherwise hide imports of concrete adapters.
func coreImport(rel, pkg, module string) (rule, fix string) {
	kernel := under(rel, "internal/sharedkernel")
	bc := bcKeyOfPath(rel)
	if !kernel && (bc == "" || appOfPath(rel) != "") {
		return "", ""
	}
	base := "internal/" + bc
	app := under(rel, base+"/application")
	if app && under(pkg, "log/slog") {
		return "PRJ-06", "log at the app boundary"
	}
	for _, root := range infrastructure {
		if under(pkg, root) {
			if app {
				return "PRJ-06", "move " + pkg + " behind a consumer-owned application port"
			}
			return "DOM-01", "move " + pkg + " into an app adapter"
		}
	}
	if !under(pkg, module) {
		return "", ""
	}
	local := strings.TrimPrefix(pkg, module+"/")
	if under(local, "internal/sharedkernel") {
		return "", ""
	}
	if kernel {
		return "HEX-01", "keep sharedkernel independent of " + pkg + "; translate in the app"
	}
	if under(local, base+"/domain") || (app && under(local, base+"/application")) {
		return "", ""
	}
	if appOfPath(local) != "" {
		return "DOM-01", "inject an application port instead of importing " + pkg
	}
	if other := bcKeyOfPath(local); other != "" && other != bc {
		return "DOM-24", "reach " + other + " through a caller-owned port (APP-17)"
	}
	if under(local, base+"/application") {
		return "DOM-01", "keep the domain independent of application"
	}
	return "HEX-01", "move the dependency on " + pkg + " to an app adapter or an allowed core package"
}

func checkImports(fset *token.FileSet, file *ast.File, rel, modPath string) []Finding {
	var findings []Finding
	appName := appOfPath(rel)
	for _, imp := range file.Imports {
		pkgPath, err := strconv.Unquote(imp.Path.Value)
		line := fset.Position(imp.Pos()).Line
		if err != nil {
			findings = append(findings, Finding{Rule: "PRJ-06", Path: rel, Line: line, Msg: "fix invalid Go import literal"})
			continue
		}
		if imp.Name != nil && imp.Name.Name == "." {
			findings = append(findings, Finding{Rule: "BP-32", Path: rel, Line: line, Msg: "do not use dot imports"})
		}
		if pkgPath == "unsafe" {
			findings = append(findings, Finding{Rule: "VUL-40", Path: rel, Line: line, Msg: "unsafe import is forbidden by default; use a safe API"})
		}
		if appName == "desktop" && under(pkgPath, "github.com/wailsapp/wails") {
			findings = append(findings, Finding{Rule: "DSK-01", Path: rel, Line: line, Msg: "keep Wails runtime imports in cmd/desktop/, not internal/desktop/"})
		}
		if rule, fix := coreImport(rel, pkgPath, modPath); rule != "" {
			findings = append(findings, Finding{Rule: rule, Path: rel, Line: line, Msg: fix})
		}
		if appName != "" && strings.HasPrefix(pkgPath, modPath+"/internal/") {
			targetApp := appOfPath(strings.TrimPrefix(pkgPath, modPath+"/"))
			if targetApp != "" && targetApp != appName {
				findings = append(findings, Finding{Rule: "ARC-04", Path: rel, Line: line, Msg: fmt.Sprintf("app %s must not import app %s", appName, targetApp)})
			}
		}
	}
	return findings
}

func checkAST(fset *token.FileSet, file *ast.File, rel string) []Finding {
	var findings []Finding
	inDomain := strings.Contains(rel, "/domain/") || strings.HasPrefix(rel, "internal/sharedkernel/")
	isIDFile := strings.HasSuffix(rel, "_id.go") || strings.HasSuffix(rel, "uuid.go") || strings.HasSuffix(rel, "actor.go")
	secretStructMethods := make(map[string]map[string]bool)
	secretTypes := make(map[string]int)

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				isSecretWrapper := isSecretTypeName(ts.Name.Name) && hasRawStringOrBytesField(st)
				hasRawSecretField := structHasRawSecretField(st)
				if isSecretWrapper || hasRawSecretField {
					secretTypes[ts.Name.Name] = fset.Position(ts.Pos()).Line
				}
				for _, field := range st.Fields.List {
					if sel, ok := field.Type.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && id.Name == "context" && sel.Sel.Name == "Context" {
							findings = append(findings, Finding{
								Rule: "BP-14",
								Path: rel,
								Line: fset.Position(field.Pos()).Line,
								Msg:  "do not store context.Context in a struct; pass ctx as the first method parameter",
							})
						}
					}
					if inDomain && field.Tag != nil && (strings.Contains(field.Tag.Value, "json:") || strings.Contains(field.Tag.Value, "db:")) {
						findings = append(findings, Finding{
							Rule: "DOM-01",
							Path: rel,
							Line: fset.Position(field.Tag.Pos()).Line,
							Msg:  "do not place json/db tags on domain types; define DTOs in the app package (ADP-02)",
						})
					}
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil && len(d.Recv.List) == 1 {
				recvName := receiverTypeName(d.Recv.List[0].Type)
				if recvName != "" {
					if secretStructMethods[recvName] == nil {
						secretStructMethods[recvName] = make(map[string]bool)
					}
					secretStructMethods[recvName][d.Name.Name] = true
				}
			}
		}
	}

	for name, line := range secretTypes {
		methods := secretStructMethods[name]
		for _, required := range []string{"String", "GoString", "LogValue"} {
			if !methods[required] {
				findings = append(findings, Finding{
					Rule: "SEC-13",
					Path: rel,
					Line: line,
					Msg:  fmt.Sprintf("secret type %s must implement redacting %s() method", name, required),
				})
			}
		}
	}

	if inDomain && !isIDFile {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "time" && sel.Sel.Name == "Now" {
					findings = append(findings, Finding{
						Rule: "DOM-12",
						Path: rel,
						Line: fset.Position(call.Pos()).Line,
						Msg:  "domain logic must not call time.Now(); accept now time.Time as a parameter",
					})
				}
			}
			return true
		})
	}
	return findings
}

func isSecretTypeName(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{"password", "passwordhash", "secret", "issuedtoken", "apikey"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

func isRawStringOrBytes(expr ast.Expr) bool {
	if id, ok := expr.(*ast.Ident); ok && id.Name == "string" {
		return true
	}
	if arr, ok := expr.(*ast.ArrayType); ok && arr.Len == nil {
		if id, ok := arr.Elt.(*ast.Ident); ok && id.Name == "byte" {
			return true
		}
	}
	return false
}

func hasRawStringOrBytesField(st *ast.StructType) bool {
	for _, field := range st.Fields.List {
		if isRawStringOrBytes(field.Type) {
			return true
		}
	}
	return false
}

func structHasRawSecretField(st *ast.StructType) bool {
	for _, field := range st.Fields.List {
		if !isRawStringOrBytes(field.Type) {
			continue
		}
		for _, ident := range field.Names {
			lower := strings.ToLower(ident.Name)
			for _, kw := range []string{"password", "secret", "apikey", "privatekey", "accesstoken", "refreshtoken"} {
				if strings.Contains(lower, kw) {
					return true
				}
			}
		}
	}
	return false
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

func countStatusConstants(file *ast.File) map[string]int {
	counts := make(map[string]int)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		lastType := ""
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if id, ok := vs.Type.(*ast.Ident); ok {
				lastType = id.Name
			}
			if strings.HasSuffix(lastType, "Status") {
				counts[lastType] += len(vs.Names)
			}
		}
	}
	return counts
}

func checkSQLAndSecrets(root string) ([]Finding, error) {
	var findings []Finding
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, ".git/") || strings.Contains(rel, "node_modules/") || strings.HasPrefix(rel, "tools/checkrules/") {
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // workspace file scan
		if err != nil {
			return err
		}
		text := string(data)
		if !strings.HasSuffix(rel, "_test.go") {
			if secretHeaderRe.MatchString(text) || tokenPrefixRe.MatchString(text) {
				findings = append(findings, Finding{
					Rule: "SEC-12",
					Path: rel,
					Msg:  "possible committed private key or secret token detected",
				})
			}
		}
		if strings.HasSuffix(rel, ".sql") {
			for i, line := range strings.Split(text, "\n") {
				if rawTsQueryRe.MatchString(line) {
					findings = append(findings, Finding{
						Rule: "ADP-30",
						Path: rel,
						Line: i + 1,
						Msg:  "use websearch_to_tsquery or plainto_tsquery instead of to_tsquery",
					})
				}
				if bareTimestampRe.MatchString(line) && !strings.Contains(strings.ToLower(line), "timestamptz") && !strings.Contains(strings.ToLower(line), "with time zone") {
					findings = append(findings, Finding{
						Rule: "ADP-16",
						Path: rel,
						Line: i + 1,
						Msg:  "use timestamptz (UTC) instead of bare TIMESTAMP",
					})
				}
			}
		}
		return nil
	})
	return findings, err
}

// checkAppliedMigrations checks that no existing migration file was modified, renamed or deleted since baseRef.
// Uses --end-of-options before baseRef so a ref starting with '-' cannot be parsed as a git flag (VUL-35).
func checkAppliedMigrations(ctx context.Context, root, baseRef string) ([]Finding, error) {
	if strings.TrimSpace(baseRef) == "" || strings.HasPrefix(baseRef, "-") {
		return nil, fmt.Errorf("invalid base revision %q", baseRef)
	}
	//nolint:gosec // fixed git binary with --end-of-options and rejected leading '-' above (VUL-35)
	cmd := exec.CommandContext(ctx, "git", "diff", "--no-renames", "--name-only", "--diff-filter=DMT", "--end-of-options", baseRef, "HEAD", "--", "migrations/", "cmd/desktop/migrations/")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git diff against %q failed: %w (%s)", baseRef, err, strings.TrimSpace(string(out)))
	}
	var findings []Finding
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		findings = append(findings, Finding{
			Rule: "ADP-18",
			Path: line,
			Msg:  "applied migration was edited, renamed or deleted; restore it and add a new migration",
		})
	}
	return findings, nil
}

func bcKeyOfPath(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) >= 3 && parts[0] == "internal" {
		if parts[2] == "domain" || parts[2] == "application" {
			return parts[1]
		}
		if len(parts) >= 4 && (parts[3] == "domain" || parts[3] == "application") {
			return parts[1] + "/" + parts[2]
		}
	}
	return ""
}

func appOfPath(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) >= 2 && parts[0] == "internal" {
		switch parts[1] {
		case "api", "worker", "cli", "desktop":
			return parts[1]
		}
	}
	return ""
}
