// Command check_structure checks that every service has the structure that
// AGENTS.md describes. Run it in the root of the repository:
//
//	go run tools/check_structure.go
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// In these lists RULES stands for the package with the business rules, such as
// group in user-group-service.
const (
	notServices = `keycloak tools`

	requiredFiles = `
		.dockerignore Dockerfile README.md docker-compose.yml go.mod go.sum
		api/openapi.yaml docs/design.md cmd/server/main.go
		internal/app/app.go
		internal/RULES/service.go internal/RULES/store.go internal/RULES/errors.go
		internal/httpapi/router.go internal/httpapi/middleware.go
		internal/httpapi/health.go internal/httpapi/errors.go internal/httpapi/json.go
		internal/postgres/store.go internal/postgres/migrate.go
		internal/auth/auth.go internal/auth/keycloak.go internal/auth/proof.go
		internal/auth/noauth.go
		internal/config/config.go`

	// A service may also have internal/<system>client and test/<system>client.
	folders = `
		api docs cmd cmd/server
		internal internal/app internal/RULES internal/httpapi internal/postgres
		internal/postgres/migrations internal/auth internal/config
		test test/app test/RULES test/httpapi test/postgres test/auth test/config
		test/support test/load`

	// copies have the same text in every service that has them, apart from the
	// service's name.
	copies = `
		internal/auth/keycloak.go internal/auth/proof.go
		internal/auth/service_token.go
		internal/httpapi/middleware.go
		internal/httpapi/health.go internal/httpapi/json.go
		internal/postgres/migrate.go`
)

// mayImport lists the packages of its own service that a package may import.
// The packages that are not here may import none.
var mayImport = map[string]string{
	"server":   "app",
	"app":      "RULES httpapi postgres auth config client",
	"httpapi":  "RULES auth",
	"postgres": "RULES",
	"client":   "RULES",
}

// mayUse lists the packages that may use HTTP and SQL.
var mayUse = map[string]string{
	"net/http":              "app httpapi auth client",
	"database/sql":          "app postgres",
	"github.com/jackc/pgx/": "app postgres",
}

func main() {
	entries, err := os.ReadDir(".")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	var services, problems []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") || has(notServices, name) {
			continue
		}
		if !strings.HasSuffix(name, "-service") {
			problems = append(problems, name+": every folder here is a service, so its name ends with -service")
			continue
		}
		services = append(services, name)
	}
	for _, name := range services {
		s := newService(name, services)
		s.check()
		problems = append(problems, s.problems...)
	}
	problems = append(problems, compareCopies(services)...)

	if len(services) == 0 {
		problems = append(problems, "no service found: run this in the root of the repository")
	}
	if len(problems) > 0 {
		fmt.Println(strings.Join(problems, "\n"))
		fmt.Printf("\nProblems: %d. AGENTS.md describes the structure.\n", len(problems))
		os.Exit(1)
	}
	fmt.Println("The structure is right:", strings.Join(services, ", "))
}

type service struct {
	name     string
	rules    string // the package with the business rules
	all      []string
	problems []string
}

func newService(name string, all []string) *service {
	words := strings.Split(strings.TrimSuffix(name, "-service"), "-")
	return &service{name: name, rules: words[len(words)-1], all: all}
}

func (s *service) report(file, problem string, args ...any) {
	s.problems = append(s.problems, s.name+"/"+file+": "+fmt.Sprintf(problem, args...))
}

func (s *service) exists(file string) bool {
	_, err := os.Stat(path.Join(s.name, file))
	return err == nil
}

// listed reports whether a file or folder of the service is in list.
func (s *service) listed(list, name string) bool {
	return has(strings.ReplaceAll(list, "RULES", s.rules), name)
}

// kind names the package in a folder the way mayImport and mayUse do.
func (s *service) kind(folder string) string {
	name := path.Base(folder)
	switch {
	case name == s.rules:
		return "RULES"
	case isClient(name):
		return "client"
	}
	return name
}

// isClient reports whether a package calls another system. Its name says which
// one, so client alone is not enough.
func isClient(name string) bool {
	return strings.HasSuffix(name, "client") && name != "client"
}

func (s *service) check() {
	for _, file := range strings.Fields(strings.ReplaceAll(requiredFiles, "RULES", s.rules)) {
		if !s.exists(file) {
			s.report(file, "is missing")
		}
	}
	module, err := os.ReadFile(path.Join(s.name, "go.mod"))
	if err == nil && !strings.HasPrefix(string(module), "module "+s.name+"\n") {
		s.report("go.mod", "the module must have the name of the folder")
	}

	err = fs.WalkDir(os.DirFS(s.name), ".", func(file string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir():
			return s.checkFolder(file)
		case strings.HasSuffix(file, "_test.go"):
			s.checkTest(file)
		case strings.HasSuffix(file, ".go"):
			s.checkSource(file)
		}
		return nil
	})
	if err != nil {
		s.report("", "%v", err)
	}
}

func (s *service) checkFolder(folder string) error {
	name, parent := path.Base(folder), path.Dir(folder)
	switch {
	case folder == ".":
		return nil
	case strings.HasPrefix(name, "."), name == "bin", name == "testdata":
		return fs.SkipDir // tools and test data
	case parent == "api", parent == "docs":
		return fs.SkipDir
	case s.listed(folders, folder):
		return nil
	case isClient(name) && (parent == "internal" || parent == "test"):
		return nil
	}
	s.report(folder, "this folder is not part of the structure")
	return fs.SkipDir
}

func (s *service) checkTest(file string) {
	mirrored, inTest := strings.CutPrefix(file, "test/")
	if !inTest {
		s.report(file, "tests stand in test/%s", strings.TrimPrefix(file, "internal/"))
		return
	}
	source := "internal/" + strings.TrimSuffix(mirrored, "_test.go") + ".go"
	if !s.exists(source) {
		s.report(file, "tests a file that doesn't exist: %s", source)
	}
}

func (s *service) checkSource(file string) {
	folder, name := path.Dir(file), path.Base(file)
	if strings.HasPrefix(file, "test/") {
		if folder != "test/support" && folder != "test/load" {
			s.report(file, "helpers for tests stand in test/support")
		}
		return
	}
	if file != "cmd/server/main.go" && path.Dir(folder) != "internal" {
		s.report(file, "no code belongs here")
		return
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), path.Join(s.name, file), nil, parser.SkipObjectResolution)
	if err != nil {
		s.report(file, "%v", err)
		return
	}
	s.checkImports(file, parsed)
	if folder == "cmd/server" {
		return
	}
	if !s.listed(requiredFiles, file) {
		s.checkTopic(file, folder, name)
	}
	test := "test/" + strings.TrimSuffix(strings.TrimPrefix(file, "internal/"), ".go") + "_test.go"
	if needsTest(parsed) && !s.exists(test) {
		s.report(file, "has no test: %s is missing", test)
	}
}

func (s *service) checkImports(file string, parsed *ast.File) {
	importer := s.kind(path.Dir(file))
	for _, spec := range parsed.Imports {
		imported, _ := strconv.Unquote(spec.Path.Value)
		module, _, _ := strings.Cut(imported, "/")
		switch {
		case module == s.name:
			if !has(mayImport[importer], s.kind(imported)) {
				s.report(file, "must not import %s", strings.TrimPrefix(imported, s.name+"/"))
			}
		case slices.Contains(s.all, module):
			s.report(file, "must not import another service: %s", imported)
		}
		for library, users := range mayUse {
			if strings.HasPrefix(imported, library) && !has(users, importer) {
				s.report(file, "must not use %s", imported)
			}
		}
	}
}

// checkTopic checks that a file of httpapi or postgres has the name of a file
// with business rules.
func (s *service) checkTopic(file, folder, name string) {
	switch folder {
	case "internal/httpapi":
		kind, topic, _ := strings.Cut(name, "_")
		if !has("admin internal app", kind) || topic == "" {
			s.report(file, "the name must start with admin_, internal_ or app_")
			return
		}
		name = topic
	case "internal/postgres":
	default:
		return
	}
	if rules := "internal/" + s.rules + "/" + name; !s.exists(rules) {
		s.report(file, "has no business rules with the same name: %s", rules)
	}
}

// needsTest reports whether a file does more than declare things: whether one
// of its functions has more than one statement.
func needsTest(file *ast.File) bool {
	return slices.ContainsFunc(file.Decls, func(declaration ast.Decl) bool {
		function, ok := declaration.(*ast.FuncDecl)
		return ok && function.Body != nil && len(function.Body.List) > 1
	})
}

// compareCopies compares the copied files of every service with those of the
// first service that has them.
func compareCopies(services []string) (problems []string) {
	for _, file := range strings.Fields(copies) {
		var first, text string
		for _, name := range services {
			content, err := os.ReadFile(path.Join(name, file))
			if err != nil {
				continue // reported as missing if every service needs it
			}
			copied := strings.ReplaceAll(string(content), name, "NAME")
			if first == "" {
				first, text = name, copied
			} else if copied != text {
				problems = append(problems, fmt.Sprintf("%s/%s: must have the same text as in %s", name, file, first))
			}
		}
	}
	return problems
}

// has reports whether list, words separated by spaces, contains word.
func has(list, word string) bool {
	return slices.Contains(strings.Fields(list), word)
}
