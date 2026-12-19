package tfwatch

import (
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
)

// Pin status values published in the pin_status label.
const (
	PinExact    = "exact"    // a single fixed version (registry "1.2.3", git sha or version tag)
	PinRange    = "range"    // an operator or multiple clauses: "~> 5.0", ">= 1.0", "< 2"
	PinUnpinned = "unpinned" // no constraint at all, a git branch/default branch, or an archive URL
	PinLocal    = "local"    // a local path module at the root, shipped with the repo itself
	PinUnknown  = "unknown"  // could not be determined (unparsable source, non-literal constraint)
)

var (
	// A bare version or "=" version is exact in Terraform; "1.2" means 1.2.0.
	exactVersionRe = regexp.MustCompile(`^=?\s*v?\d+(\.\d+){0,2}([-+][0-9A-Za-z.\-+]+)?$`)
	gitSHARe       = regexp.MustCompile(`^[0-9a-f]{40}$`)
	gitTagRe       = regexp.MustCompile(`^v?\d+(\.\d+){1,2}([-+][0-9A-Za-z.\-+]+)?$`)
)

// classifyConstraint classifies a Terraform version constraint string.
//
// Clauses are ANDed, so if any clause is a single fixed version the whole
// constraint can only resolve to that version and counts as exact. This
// matters for provider constraints in .terraform.lock.hcl, which merge the
// requirements of every module: a root pin of "5.2.0" next to a loose
// ">= 1.0" in an inner module is "5.2.0, >= 1.0" and still exact.
func classifyConstraint(constraint string) string {
	c := strings.TrimSpace(constraint)
	switch {
	case c == "":
		return PinUnpinned
	case c == unresolved:
		return PinUnknown
	}
	for _, clause := range strings.Split(c, ",") {
		if exactVersionRe.MatchString(strings.TrimSpace(clause)) {
			return PinExact
		}
	}
	return PinRange
}

// classifyGitRef classifies the ?ref= value of a git module source. Only a full
// commit SHA is immutable. A version tag is reported as exact, but tags can be
// moved by anyone with push access, so prefer SHAs. A branch name or a missing
// ref follows whatever the branch currently points at.
func classifyGitRef(ref string) string {
	switch {
	case gitSHARe.MatchString(ref), gitTagRe.MatchString(ref):
		return PinExact
	default:
		return PinUnpinned
	}
}

// moduleCall is one `module "name" {}` block found in a module's source.
type moduleCall struct {
	Source  string
	Version string // constraint as written; "" if absent, unresolved if not literal
}

// loadFiles parses all *.tf and *.tf.json files in dir, in lexical order.
// Files that cannot be read or parsed are skipped with a warning, and complete
// is false so callers do not mistake "could not read" for "not declared".
func loadFiles(parser *hclparse.Parser, dir string) (out []*hcl.File, complete bool) {
	complete = true
	for _, pattern := range []string{"*.tf", "*.tf.json"} {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			continue
		}
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil {
				log.Printf("Warning: cannot read %s: %v", path, err)
				complete = false
				continue
			}
			var (
				f    *hcl.File
				diag hcl.Diagnostics
			)
			if strings.HasSuffix(path, ".json") {
				f, diag = parser.ParseJSON(data, path)
			} else {
				f, diag = parser.ParseHCL(data, path)
			}
			if diag.HasErrors() {
				log.Printf("Warning: skipping %s: %v", path, diag)
				complete = false
				continue
			}
			out = append(out, f)
		}
	}
	return out, complete
}

// moduleCalls returns the module blocks declared in dir, keyed by block name.
// complete is false if any file in dir could not be read or parsed, in which
// case a missing entry does not prove the module is undeclared.
func moduleCalls(dir string) (calls map[string]moduleCall, complete bool) {
	calls = map[string]moduleCall{}
	files, complete := loadFiles(hclparse.NewParser(), dir)
	for _, f := range files {
		content, _, diag := f.Body.PartialContent(&hcl.BodySchema{
			Blocks: []hcl.BlockHeaderSchema{{Type: "module", LabelNames: []string{"name"}}},
		})
		if diag.HasErrors() {
			complete = false
			continue
		}
		for _, b := range content.Blocks {
			attrs, diag := b.Body.JustAttributes()
			if diag.HasErrors() {
				// Blocks with nested content (e.g. providers = {}) still expose
				// source/version through PartialContent below.
				attrs = partialAttrs(b.Body)
			}
			call := moduleCall{}
			call.Source, _, _ = stringAttr(attrs, "source")
			call.Version = literalOrUnresolved(attrs, "version")
			calls[b.Labels[0]] = call
		}
	}
	return calls, complete
}

// partialAttrs extracts source and version from a block body that may contain
// nested blocks or attributes JustAttributes rejects.
func partialAttrs(body hcl.Body) hcl.Attributes {
	content, _, _ := body.PartialContent(&hcl.BodySchema{
		Attributes: []hcl.AttributeSchema{{Name: "source"}, {Name: "version"}},
	})
	if content == nil {
		return nil
	}
	return content.Attributes
}

// resolvedModule is the fully resolved version/pin information for a module.
type resolvedModule struct {
	Version    string
	Constraint string
	PinStatus  string
}

// resolveModules computes version, constraint and pin status for every entry.
// entries are keyed by modules.json Key; "" is the root module.
func (p *Parser) resolveModules(entries []moduleEntry) map[string]resolvedModule {
	byKey := make(map[string]moduleEntry, len(entries))
	for _, e := range entries {
		byKey[e.Key] = e
	}

	callCache := map[string]map[string]moduleCall{}
	callsFor := func(dir string) map[string]moduleCall {
		if c, ok := callCache[dir]; ok {
			return c
		}
		c, _ := moduleCalls(filepath.Join(p.directory, dir))
		callCache[dir] = c
		return c
	}

	resolved := make(map[string]resolvedModule, len(entries))
	var resolve func(key string) resolvedModule
	resolve = func(key string) resolvedModule {
		if r, ok := resolved[key]; ok {
			return r
		}
		e := byKey[key]
		parentKey, name := splitModuleKey(key)

		var call moduleCall
		var declared bool
		if parent, ok := byKey[parentKey]; ok {
			dir := parent.Dir
			if dir == "" {
				dir = "."
			}
			call, declared = callsFor(dir)[name]
		}

		r := resolvedModule{Version: moduleVersion(e)}
		switch {
		case isLocalSource(e):
			if parentKey == "" {
				r.PinStatus = PinLocal
			} else {
				// Ships inside its parent module, so it is exactly as pinned as the parent.
				pr := resolve(parentKey)
				r = resolvedModule{Version: pr.Version, Constraint: pr.Constraint, PinStatus: pr.PinStatus}
			}
		case isGitSource(e.Source):
			r.Constraint = r.Version
			r.PinStatus = classifyGitRef(gitRef(e.Source))
		case e.Version != "" && !declared:
			// Registry module whose declaration we could not find or read (parse
			// failure, missing file). Not knowing is not the same as unpinned.
			log.Printf("Warning: cannot find the declaration of module %q; pin_status=unknown", key)
			r.PinStatus = PinUnknown
		case e.Version != "":
			// Registry module: the constraint lives in the declaring module's .tf.
			r.Constraint = call.Version
			r.PinStatus = classifyConstraint(call.Version)
		default:
			r.PinStatus = PinUnpinned
		}
		resolved[key] = r
		return r
	}

	for _, e := range entries {
		resolve(e.Key)
	}
	return resolved
}

// splitModuleKey splits "a.b.c" into ("a.b", "c"); a top-level key has parent "".
func splitModuleKey(key string) (parent, name string) {
	if i := strings.LastIndex(key, "."); i >= 0 {
		return key[:i], key[i+1:]
	}
	return "", key
}

func isLocalSource(e moduleEntry) bool {
	return e.Source == "" || strings.HasPrefix(e.Source, "./") || strings.HasPrefix(e.Source, "../")
}

func isGitSource(src string) bool {
	return strings.HasPrefix(src, "git::") || strings.HasPrefix(src, "git@") ||
		strings.HasPrefix(src, "github.com/") || strings.HasPrefix(src, "bitbucket.org/")
}

// gitRef extracts the ref query parameter from a git module source, or "".
func gitRef(src string) string {
	_, query, ok := strings.Cut(src, "?")
	if !ok {
		return ""
	}
	if i := strings.Index(query, "#"); i >= 0 {
		query = query[:i]
	}
	for _, kv := range strings.Split(query, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "ref" {
			return v
		}
	}
	return ""
}

var (
	// userinfo in http(s)/ftp URLs may be a token or user:password. ssh URLs
	// (git@host) carry only a username and are left alone.
	httpUserinfoRe   = regexp.MustCompile(`((?:^|::)(?:https?|ftp)://)[^/@\s]+@`)
	sensitiveParamRe = regexp.MustCompile(`(?i)(token|secret|passw|sshkey|access_?key|api_?key|credential|auth)`)
)

// redactSource removes credentials from a module source before it is printed
// or published as a metric label: userinfo in URLs, and the values of query
// parameters whose names suggest a secret (go-getter's sshkey, token, ...).
func redactSource(src string) string {
	src = httpUserinfoRe.ReplaceAllString(src, "${1}")
	base, query, ok := strings.Cut(src, "?")
	if !ok {
		return src
	}
	parts := strings.Split(query, "&")
	for i, kv := range parts {
		if k, _, ok := strings.Cut(kv, "="); ok && sensitiveParamRe.MatchString(k) {
			parts[i] = k + "=REDACTED"
		}
	}
	return base + "?" + strings.Join(parts, "&")
}
