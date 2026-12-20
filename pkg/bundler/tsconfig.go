package bundler

import (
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
	subs           []string
}

// loadPathAliases finds the tsconfig.json (else jsconfig.json) beside
// entry or above it, as far as the root of fsys, and reads its paths.
// Without one there are no aliases.
func loadPathAliases(fsys fs.FS, entry string) (*pathAliases, error) {
	dir := path.Dir(path.Clean(entry))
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

// tsconfigSettings is the merged compilerOptions.paths and .baseUrl,
// each with the directory of the config that declared it, so a relative
// value inherited through extends keeps resolving where it was written.
type tsconfigSettings struct {
	paths      map[string][]string
	pathsDir   string
	baseURL    string
	baseURLDir string
	hasBaseURL bool
}

func (s *tsconfigSettings) merge(o tsconfigSettings) {
	if o.paths != nil {
		s.paths, s.pathsDir = o.paths, o.pathsDir
	}
	if o.hasBaseURL {
		s.baseURL, s.baseURLDir, s.hasBaseURL = o.baseURL, o.baseURLDir, true
	}
}

type tsconfigFile struct {
	Extends         json.RawMessage `json:"extends"`
	CompilerOptions *struct {
		BaseURL *string              `json:"baseUrl"`
		Paths   *map[string][]string `json:"paths"`
	} `json:"compilerOptions"`
}

// loadTsconfig reads file and the configs it extends. A missing or
// non-relative extends target contributes nothing: the config an app
// extends by default, ./.nsgo/tsconfig.json, is written by the tool
// and absent from a fresh checkout, and its absence must not fail a
// build that worked before aliases were read. A cycle is an error.
func loadTsconfig(fsys fs.FS, file string) (*pathAliases, error) {
	s, err := readTsconfig(fsys, path.Clean(file), nil)
	if err != nil {
		return nil, err
	}
	if s.paths == nil {
		return nil, nil
	}
	base := s.pathsDir
	if s.hasBaseURL {
		if strings.HasPrefix(s.baseURL, "/") {
			base = path.Clean(strings.TrimPrefix(s.baseURL, "/"))
		} else {
			base = path.Join(s.baseURLDir, s.baseURL)
		}
	}
	a := &pathAliases{base: base}
	for key, subs := range s.paths {
		p := aliasPattern{key: key, subs: slices.DeleteFunc(slices.Clone(subs), func(v string) bool { return v == "" })}
		if i := strings.IndexByte(key, '*'); i >= 0 {
			p.hasStar = true
			p.prefix, p.suffix = key[:i], key[i+1:]
		}
		a.patterns = append(a.patterns, p)
	}
	// Deterministic scan; candidates picks the best match regardless.
	slices.SortFunc(a.patterns, func(x, y aliasPattern) int { return strings.Compare(x.key, y.key) })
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
			out.paths, out.pathsDir = *raw.CompilerOptions.Paths, dir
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
	if ext != "." && ext != ".." && !strings.HasPrefix(ext, "./") && !strings.HasPrefix(ext, "../") {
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
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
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
		if c == '/' && i+1 < len(data) && (data[i+1] == '/' || data[i+1] == '*') {
			block := data[i+1] == '*'
			i += 2
			for ; i < len(data); i++ {
				if block && data[i] == '*' && i+1 < len(data) && data[i+1] == '/' {
					i++
					break
				}
				if !block && data[i] == '\n' {
					i--
					break
				}
			}
			clean = append(clean, ' ')
			continue
		}
		clean = append(clean, c)
	}
	var out []byte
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
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(clean) && (clean[j] == ' ' || clean[j] == '\t' || clean[j] == '\n' || clean[j] == '\r') {
				j++
			}
			if j < len(clean) && (clean[j] == '}' || clean[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// candidates returns the files spec's best paths match names, in the
// order paths lists them, and the pattern that matched: an exact key
// over any *-pattern, else the longest prefix before its *.
func (a *pathAliases) candidates(spec string) (files []string, pattern string, matched bool) {
	var exact, wild *aliasPattern
	for i := range a.patterns {
		p := &a.patterns[i]
		if !p.hasStar {
			if p.key == spec {
				exact = p
			}
			continue
		}
		if len(spec) < len(p.prefix)+len(p.suffix) || !strings.HasPrefix(spec, p.prefix) || !strings.HasSuffix(spec, p.suffix) {
			continue
		}
		if wild == nil ||
			len(p.prefix) > len(wild.prefix) ||
			(len(p.prefix) == len(wild.prefix) && len(p.suffix) > len(wild.suffix)) {
			wild = p
		}
	}
	best := exact
	if best == nil {
		best = wild
	}
	if best == nil {
		return nil, "", false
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
	return files, best.key, true
}

func (a *pathAliases) join(sub string) string {
	if strings.HasPrefix(sub, "/") {
		return path.Clean(strings.TrimPrefix(sub, "/"))
	}
	return path.Join(a.base, sub)
}

// resolve is candidates' first file fsys holds, as resolve finds it:
// the file, with an extension, or its index. A .d.ts is a type, never
// a module to bundle, so a types-only mapping resolves nothing here.
func (a *pathAliases) resolve(fsys fs.FS, spec string) (string, string, bool) {
	files, pattern, matched := a.candidates(spec)
	for _, f := range files {
		if strings.HasSuffix(f, ".d.ts") {
			continue
		}
		if resolved, ok := resolve(fsys, f); ok && !strings.HasSuffix(resolved, ".d.ts") {
			return resolved, pattern, matched
		}
	}
	return "", pattern, matched
}
