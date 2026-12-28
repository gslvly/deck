package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type listEntry struct {
	Name    string `json:"n"`
	Dir     bool   `json:"d"`
	Link    bool   `json:"l"`
	Hidden  bool   `json:"h"`
	Ignored bool   `json:"i"` // 被 git 忽略
}

type listResult struct {
	Path    string      `json:"path"`
	Entries []listEntry `json:"entries"`
}

type statResult struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Dir    bool   `json:"dir"`
}

func expandPath(home, p string) string {
	if p == "" || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Clean(filepath.Join(home, p[2:]))
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(home, p))
}

func listDir(home, p string, hidden bool) (listResult, error) {
	dir := expandPath(home, p)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return listResult{}, err
	}
	out := make([]listEntry, 0, len(ents))
	for _, e := range ents {
		name := e.Name()
		h := strings.HasPrefix(name, ".")
		if h && !hidden {
			continue
		}
		isLink := e.Type()&os.ModeSymlink != 0
		isDir := e.IsDir()
		if isLink {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = st.IsDir()
			} else {
				isDir = false
			}
		}
		out = append(out, listEntry{
			Name:   name,
			Dir:    isDir,
			Link:   isLink,
			Hidden: h,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return naturalLess(out[i].Name, out[j].Name)
	})
	markIgnored(dir, out)
	return listResult{Path: dir, Entries: out}, nil
}

func statPath(home, p string) statResult {
	full := expandPath(home, p)
	st, err := os.Stat(full)
	if err != nil {
		return statResult{Path: full, Exists: false, Dir: false}
	}
	return statResult{Path: full, Exists: true, Dir: st.IsDir()}
}

func completeDir(home, prefix string) []string {
	tilde := strings.HasPrefix(prefix, "~")
	var dir, base string
	switch {
	case strings.HasSuffix(prefix, "/"):
		dir = expandPath(home, prefix)
		base = ""
	case strings.LastIndexByte(prefix, '/') >= 0:
		idx := strings.LastIndexByte(prefix, '/')
		dir = expandPath(home, prefix[:idx+1])
		base = prefix[idx+1:]
	default:
		full := expandPath(home, prefix)
		dir = filepath.Dir(full)
		base = filepath.Base(full)
	}

	ents, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	lb := strings.ToLower(base)
	res := make([]string, 0)
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(strings.ToLower(name), lb) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = st.IsDir()
			} else {
				isDir = false
			}
		}
		if !isDir {
			continue
		}
		p := filepath.Join(dir, name)
		if tilde && (p == home || strings.HasPrefix(p, home+"/")) {
			p = "~" + p[len(home):]
		}
		res = append(res, p)
	}
	sort.Slice(res, func(i, j int) bool {
		return naturalLess(res[i], res[j])
	})
	if len(res) > 50 {
		res = res[:50]
	}
	return res
}

// naturalLess performs case-insensitive natural ordering (numeric chunks compared by value).
func naturalLess(a, b string) bool {
	ra := []rune(a)
	rb := []rune(b)
	ia, ib := 0, 0
	for ia < len(ra) && ib < len(rb) {
		ca, cb := ra[ia], rb[ib]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			// Skip leading zeros for numeric value comparison.
			sa, sb := ia, ib
			for ia < len(ra) && unicode.IsDigit(ra[ia]) {
				ia++
			}
			for ib < len(rb) && unicode.IsDigit(rb[ib]) {
				ib++
			}
			na := trimLeadingZeros(ra[sa:ia])
			nb := trimLeadingZeros(rb[sb:ib])
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			for k := 0; k < len(na); k++ {
				if na[k] != nb[k] {
					return na[k] < nb[k]
				}
			}
			// Equal numeric value; prefer shorter raw representation (fewer leading zeros).
			if (ia - sa) != (ib - sb) {
				return (ia - sa) < (ib - sb)
			}
			continue
		}
		la := unicode.ToLower(ca)
		lb := unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	if len(ra) != len(rb) {
		return len(ra) < len(rb)
	}
	return a < b
}

func trimLeadingZeros(r []rune) []rune {
	i := 0
	for i < len(r)-1 && r[i] == '0' {
		i++
	}
	return r[i:]
}
