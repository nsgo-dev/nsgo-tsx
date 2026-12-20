package bundler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// pathAliases is an app's tsconfig paths (compilerOptions.paths), which
// let it import its own files by alias, as `from "@app/ui"`, instead of
// by relative path. A bare import no alias resolves keeps naming a
// module the runtime serves, as before.
type pathAliases struct {
	patterns []aliasPattern
	// base is the directory a substitution resolves against: the
	// config's baseUrl when it sets one, else the directory of the
	// config that declares paths (TypeScript's modern default).
	base string
}

type aliasPattern struct {
	key            string
	prefix, suffix string
	hasStar        bool
	declOnly       bool
	subs           []string
}

// loadPathAliases finds the tsconfig.json (else jsconfig.json) beside
// entry or above it, as far as the root of fsys, and reads its paths.
// Without one there are no aliases.
func loadPathAliases(fsys fs.FS, entry string) (*pathAliases, error) {
	dir := path.Dir(cleanPath(entry))
	for {
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			p := path.Join(dir, name)
			if fi, err := fs.Stat(fsys, p); err == nil && !fi.IsDir() {
				return loadTsconfig(fsys, p)
			}
		}
		if dir == "." {
			return nil, nil
		}
		dir = path.Dir(dir)
	}
}

type pathEntry struct {
	key  string
	subs []string
}

// orderedPaths decodes compilerOptions.paths while keeping JSON key
// declaration order, so equal-length prefix patterns tie-break the same
// way TypeScript's findBestPatternMatch does.
type orderedPaths struct {
	entries []pathEntry
}

func (o *orderedPaths) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("compilerOptions.paths must be an object")
	}
	o.entries = []pathEntry{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		key := kt.(string)
		var subs []string
		if err := dec.Decode(&subs); err != nil {
			return fmt.Errorf("paths[%q]: %w", key, err)
		}
		if i := slices.IndexFunc(o.entries, func(e pathEntry) bool { return e.key == key }); i >= 0 {
			o.entries[i].subs = subs
		} else {
			o.entries = append(o.entries, pathEntry{key: key, subs: subs})
		}
	}
	_, err = dec.Token()
	return err
}

// tsconfigSettings is the merged compilerOptions.paths and .baseUrl,
// each with the directory of the config that declared it, so a relative
// value inherited through extends keeps resolving where it was written.
type tsconfigSettings struct {
	paths      []pathEntry
	pathsDir   string
	pathsFile  string
	hasPaths   bool
	baseURL    string
	baseURLDir string
	hasBaseURL bool
}

func (s *tsconfigSettings) merge(o tsconfigSettings) {
	if o.hasPaths {
		s.paths, s.pathsDir, s.pathsFile, s.hasPaths = o.paths, o.pathsDir, o.pathsFile, true
	}
	if o.hasBaseURL {
		s.baseURL, s.baseURLDir, s.hasBaseURL = o.baseURL, o.baseURLDir, true
	}
}

type tsconfigFile struct {
	Extends         json.RawMessage `json:"extends"`
	CompilerOptions *struct {
		BaseURL *string       `json:"baseUrl"`
		Paths   *orderedPaths `json:"paths"`
	} `json:"compilerOptions"`
}

// loadTsconfig reads file and the configs it extends. A missing or
// non-relative extends target contributes nothing: the config an app
// extends by default, ./.nsgo/tsconfig.json, is written by the tool
// and absent from a fresh checkout, and its absence must not fail a
// build that worked before aliases were read. A cycle is an error.
func loadTsconfig(fsys fs.FS, file string) (*pathAliases, error) {
	s, err := readTsconfig(fsys, cleanPath(file), nil)
	if err != nil {
		return nil, err
	}
	if !s.hasPaths {
		return nil, nil
	}
	base := s.pathsDir
	if s.hasBaseURL {
		baseURL := strings.ReplaceAll(s.baseURL, "\\", "/")
		if strings.HasPrefix(baseURL, "/") {
			base = path.Clean(strings.TrimLeft(baseURL, "/"))
		} else {
			base = path.Join(s.baseURLDir, baseURL)
		}
	}
	a := &pathAliases{base: base}
	for _, entry := range s.paths {
		if strings.Count(entry.key, "*") > 1 {
			return nil, fmt.Errorf("%s: paths pattern %q can have at most one '*'", s.pathsFile, entry.key)
		}
		var subs []string
		for _, sub := range entry.subs {
			if sub == "" {
				continue
			}
			if strings.Count(sub, "*") > 1 {
				return nil, fmt.Errorf("%s: substitution %q for paths pattern %q can have at most one '*'", s.pathsFile, sub, entry.key)
			}
			subs = append(subs, strings.ReplaceAll(sub, "\\", "/"))
		}
		p := aliasPattern{
			key:      entry.key,
			subs:     subs,
			declOnly: len(subs) > 0 && !slices.ContainsFunc(subs, func(v string) bool { return !isDecl(v) }),
		}
		if i := strings.IndexByte(entry.key, '*'); i >= 0 {
			p.hasStar = true
			p.prefix, p.suffix = entry.key[:i], entry.key[i+1:]
		}
		a.patterns = append(a.patterns, p)
	}
	if len(a.patterns) == 0 {
		return nil, nil
	}
	return a, nil
}

func readTsconfig(fsys fs.FS, file string, chain []string) (tsconfigSettings, error) {
	var out tsconfigSettings
	if slices.Contains(chain, file) {
		return out, fmt.Errorf("tsconfig: circular extends: %s -> %s", strings.Join(chain, " -> "), file)
	}
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return out, fmt.Errorf("%s: %w", file, err)
	}
	var raw tsconfigFile
	if err := json.Unmarshal(stripJSONC(data), &raw); err != nil {
		return out, fmt.Errorf("%s: %w", file, err)
	}
	chain = append(slices.Clone(chain), file)
	dir := path.Dir(file)
	extends, err := extendsList(raw.Extends)
	if err != nil {
		return out, fmt.Errorf("%s: %w", file, err)
	}
	for _, ext := range extends {
		target, found := extendsFile(fsys, dir, ext)
		if !found {
			continue
		}
		base, err := readTsconfig(fsys, target, chain)
		if err != nil {
			return out, err
		}
		out.merge(base)
	}
	if raw.CompilerOptions != nil {
		if raw.CompilerOptions.Paths != nil {
			out.paths, out.pathsDir, out.pathsFile, out.hasPaths = raw.CompilerOptions.Paths.entries, dir, file, true
		}
		if raw.CompilerOptions.BaseURL != nil {
			out.baseURL, out.baseURLDir, out.hasBaseURL = *raw.CompilerOptions.BaseURL, dir, true
		}
	}
	return out, nil
}

func extendsList(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return many, nil
	}
	return nil, fmt.Errorf("extends is a string or an array of strings")
}

// extendsFile is the existing file a relative extends names: itself,
// with .json, or a tsconfig.json in it. A bare extends names a package
// the app's filesystem does not hold, so it finds nothing.
func extendsFile(fsys fs.FS, dir, ext string) (string, bool) {
	ext = strings.ReplaceAll(ext, "\\", "/")
	if !isRelative(ext) {
		return "", false
	}
	base := path.Join(dir, ext)
	for _, c := range []string{base, base + ".json", path.Join(base, "tsconfig.json")} {
		if fi, err := fs.Stat(fsys, c); err == nil && !fi.IsDir() {
			return c, true
		}
	}
	return "", false
}

// stripJSONC drops comments and trailing commas outside strings, as
// tsconfig readers allow. A structural error left in the text is the
// JSON decoder's to report.
func stripJSONC(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	var clean []byte
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c == '"' {
			clean = append(clean, c)
			for i++; i < len(data); i++ {
				clean = append(clean, data[i])
				if data[i] == '\\' && i+1 < len(data) {
					i++
					clean = append(clean, data[i])
				} else if data[i] == '"' {
					break
				}
			}
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '/' {
			for i += 2; i < len(data) && data[i] != '\n'; i++ {
			}
			if i < len(data) {
				clean = append(clean, '\n')
			}
			continue
		}
		if c == '/' && i+1 < len(data) && data[i+1] == '*' {
			closed := false
			j := i + 2
			for ; j+1 < len(data); j++ {
				if data[j] == '*' && data[j+1] == '/' {
					closed = true
					break
				}
			}
			if !closed {
				clean = append(clean, c)
				continue
			}
			clean = append(clean, ' ')
			for k := i + 2; k < j; k++ {
				if data[k] == '\n' {
					clean = append(clean, '\n')
				}
			}
			i = j + 1
			continue
		}
		clean = append(clean, c)
	}
	var out []byte
	var prev byte
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if c == '"' {
			out = append(out, c)
			for i++; i < len(clean); i++ {
				out = append(out, clean[i])
				if clean[i] == '\\' && i+1 < len(clean) {
					i++
					out = append(out, clean[i])
				} else if clean[i] == '"' {
					break
				}
			}
			prev = '"'
			continue
		}
		if c == ',' && prev != 0 && prev != '{' && prev != '[' && prev != ',' {
			j := i + 1
			for j < len(clean) && (clean[j] == ' ' || clean[j] == '\t' || clean[j] == '\n' || clean[j] == '\r') {
				j++
			}
			if j < len(clean) && (clean[j] == '}' || clean[j] == ']') {
				continue
			}
		}
		out = append(out, c)
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			prev = c
		}
	}
	return out
}

// candidates returns the files spec's best paths match names, in the
// order paths lists them, and the pattern that matched: an exact key
// over any *-pattern, else the longest prefix before its * (ties broken
// by declaration order in paths, matching TypeScript).
func (a *pathAliases) candidates(spec string) (files []string, best *aliasPattern) {
	var exact, wild *aliasPattern
	for i := range a.patterns {
		p := &a.patterns[i]
		if !p.hasStar {
			if p.key == spec {
				exact = p
				break
			}
			continue
		}
		if len(spec) < len(p.prefix)+len(p.suffix) || !strings.HasPrefix(spec, p.prefix) || !strings.HasSuffix(spec, p.suffix) {
			continue
		}
		if wild == nil || len(p.prefix) > len(wild.prefix) {
			wild = p
		}
	}
	best = exact
	if best == nil {
		best = wild
	}
	if best == nil {
		return nil, nil
	}
	captured := ""
	if best.hasStar {
		captured = spec[len(best.prefix) : len(spec)-len(best.suffix)]
	}
	for _, sub := range best.subs {
		if best.hasStar {
			sub = strings.Replace(sub, "*", captured, 1)
		}
		files = append(files, a.join(sub))
	}
	return files, best
}

func (a *pathAliases) join(sub string) string {
	if strings.HasPrefix(sub, "/") {
		return path.Clean(strings.TrimLeft(sub, "/"))
	}
	return path.Join(a.base, sub)
}

func isDecl(p string) bool {
	return strings.HasSuffix(p, ".d.ts") || strings.HasSuffix(p, ".d.mts") || strings.HasSuffix(p, ".d.cts")
}

func hasDecl(fsys fs.FS, p string) bool {
	var candidates []string
	if isDecl(p) {
		candidates = append(candidates, p)
	} else {
		candidates = append(candidates, p+".d.ts", p+".d.mts", p+".d.cts", path.Join(p, "index.d.ts"))
	}
	for _, c := range candidates {
		if fi, err := fs.Stat(fsys, c); err == nil && !fi.IsDir() {
			return true
		}
	}
	return false
}

// resolve returns candidates' first runtime file fsys holds, as resolve
// finds it: the file, with an extension, or its index. A .d.ts is a
// type declaration, never a module to bundle; external is true when no
// pattern matched, when the catch-all "*" matched no runtime file, or
// when the match resolves only to type declarations.
func (a *pathAliases) resolve(fsys fs.FS, spec string) (resolved, pattern string, external bool) {
	files, best := a.candidates(spec)
	if best == nil {
		return "", "", true
	}
	declFound := best.declOnly
	for _, f := range files {
		if isDecl(f) {
			declFound = true
			continue
		}
		if r, ok := resolve(fsys, f); ok && !isDecl(r) {
			return r, best.key, false
		}
		if !declFound && hasDecl(fsys, f) {
			declFound = true
		}
	}
	return "", best.key, best.key == "*" || declFound
}
