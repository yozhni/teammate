package stack

import (
	"sort"
	"strings"
)

// frameworkRule maps a dependency identifier to a human-readable framework name.
type frameworkRule struct {
	// Dependency is the canonical dependency name or module path fragment.
	Dependency string
	// Framework is the label reported when Dependency is present.
	Framework string
}

// frameworkRules is the table of recognised dependencies across ecosystems.
// Extend by appending a rule; matching is handled by matchDependency.
var frameworkRules = []frameworkRule{
	// Go
	{"gin-gonic/gin", "gin"},
	{"labstack/echo", "echo"},
	{"go-chi/chi", "chi"},
	{"gofiber/fiber", "fiber"},
	{"gorilla/mux", "gorilla-mux"},
	{"spf13/cobra", "cobra"},
	{"spf13/viper", "viper"},
	{"gorm.io/gorm", "gorm"},
	{"jackc/pgx", "pgx"},
	{"go-redis/redis", "redis"},
	{"google.golang.org/grpc", "grpc"},
	// JavaScript / TypeScript
	{"react", "react"},
	{"next", "next.js"},
	{"vue", "vue"},
	{"express", "express"},
	{"@nestjs/core", "nestjs"},
	{"@angular/core", "angular"},
	{"svelte", "svelte"},
	{"axios", "axios"},
	{"redux", "redux"},
	{"prisma", "prisma"},
	{"mongoose", "mongoose"},
	{"typescript", "typescript"},
	// Python
	{"django", "django"},
	{"flask", "flask"},
	{"fastapi", "fastapi"},
	{"sqlalchemy", "sqlalchemy"},
	{"pytest", "pytest"},
	{"celery", "celery"},
	{"pydantic", "pydantic"},
	// Rust
	{"axum", "axum"},
	{"actix-web", "actix"},
	{"tokio", "tokio"},
	{"rocket", "rocket"},
	{"diesel", "diesel"},
	// Java / Kotlin
	{"spring-boot", "spring-boot"},
	{"spring-core", "spring"},
	{"quarkus", "quarkus"},
	{"junit", "junit"},
	{"hibernate", "hibernate"},
	// Ruby
	{"rails", "rails"},
	{"sinatra", "sinatra"},
	{"rspec", "rspec"},
}

// matchDependency reports whether dep refers to needle, tolerating package
// naming conventions while avoiding false positives:
//   - "github.com/gin-gonic/gin" matches "gin-gonic/gin" (module path suffix)
//   - "react-dom" matches "react" (scoped/companion package prefix)
//   - "ginx" does NOT match "gin"
func matchDependency(dep, needle string) bool {
	if dep == needle {
		return true
	}
	if needle != "" && strings.HasSuffix(dep, "/"+needle) {
		return true
	}
	for _, sep := range []string{"-", "_", "."} {
		if needle != "" && strings.HasPrefix(dep, needle+sep) {
			return true
		}
	}
	return false
}

// matchFrameworks returns the sorted, de-duplicated framework names implied by
// the given dependency map.
func matchFrameworks(deps map[string]string) []string {
	seen := make(map[string]bool)
	for dep := range deps {
		for _, rule := range frameworkRules {
			if matchDependency(dep, rule.Dependency) {
				seen[rule.Framework] = true
			}
		}
	}
	return sortedKeys(seen)
}

// sortedKeys returns the keys of a set in sorted order.
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
