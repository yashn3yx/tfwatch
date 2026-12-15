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
	PinExact      = "exact"      // a single fixed version (registry "1.2.3", git sha or version tag)
	PinRange      = "range"      // an operator or multiple clauses: "~> 5.0", ">= 1.0", "< 2"
	PinUnpinned   = "unpinned"   // no constraint at all, a git branch/default branch, or an archive URL
	PinLocal      = "local"      // a local path module at the root, shipped with the repo itself
	pinNotChecked = "unresolved" // constraint is not a literal (variable, function)
)

var (
	exactVersionRe = regexp.MustCompile(`^=?\s*v?\d+\.\d+\.\d+([-+][0-9A-Za-z.\-+]+)?$`)
	gitSHARe       = regexp.MustCompile(`^[0-9a-f]{40}$`)
	gitTagRe       = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+][0-9A-Za-z.\-+]+)?$`)
)

// classifyConstraint classifies a Terraform version constraint string.
// Only a single fixed version counts as exact; anything with an operator
// (other than "=") or several clauses accepts more than one version.
func classifyConstraint(constraint string) string {
	c := strings.TrimSpace(constraint)
	switch {
	case c == "":
		return PinUnpinned
	case c == unresolved:
		return pinNotChecked
	case exactVersionRe.MatchString(c):
		return PinExact
	default:
		return PinRange
	}
}

// classifyGitRef classifies the ?ref= value of a git module source. A full
// commit SHA is the only immutable reference; a version tag is treated as
// exact (tags can move, which is why SHAs are preferable); a branch name or a
// missing ref follows whatever the branch currently points at.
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
// Files that fail to parse are skipped with a warning.
func loadFiles(parser *hclparse.Parser, dir string) []*hcl.File {
	var out []*hcl.File
	for _, pattern := range []string{"*.tf", "*.tf.json"} {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			continue
		}
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil {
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
				continue
			}
			out = append(out, f)
		}
	}
	return out
}

// moduleCalls returns the module blocks declared in dir, keyed by block name.
func moduleCalls(dir string) map[string]moduleCall {
	calls := map[string]moduleCall{}
	for _, f := range loadFiles(hclparse.NewParser(), dir) {
		content, _, diag := f.Body.PartialContent(&hcl.BodySchema{
			Blocks: []hcl.BlockHeaderSchema{{Type: "module", LabelNames: []string{"name"}}},
		})
		if diag.HasErrors() {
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
	return calls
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
		c := moduleCalls(filepath.Join(p.directory, dir))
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
		if parent, ok := byKey[parentKey]; ok {
			dir := parent.Dir
			if dir == "" {
				dir = "."
			}
			call = callsFor(dir)[name]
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

// gitRef extracts the ref= query value from a git module source, or "".
func gitRef(src string) string {
	i := strings.Index(src, "ref=")
	if i < 0 {
		return ""
	}
	ref := src[i+len("ref="):]
	if j := strings.IndexAny(ref, "&#"); j >= 0 {
		ref = ref[:j]
	}
	return ref
}
