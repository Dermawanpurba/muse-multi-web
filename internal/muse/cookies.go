package muse

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
)

// StoredCookie represents a single cookie stored encrypted in SQLite for an account.
type StoredCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain,omitempty"`
	Path   string `json:"path,omitempty"`
}

// ParseCookies parses Cookie header strings, EditThisCookie/Cookie-Editor JSON arrays,
// or newline-separated key=value pairs, rejecting invalid/CR-LF or non-muse domains.
func ParseCookies(raw string) ([]StoredCookie, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("cookie input is empty")
	}

	var parsed []StoredCookie
	if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
		p, err := parseJSONCookies(trimmed)
		if err != nil {
			return nil, err
		}
		parsed = p
	} else {
		parsed = parseHeaderOrLines(trimmed)
	}

	dedup := make(map[string]StoredCookie)
	for _, c := range parsed {
		name := strings.TrimSpace(c.Name)
		val := strings.TrimSpace(c.Value)
		if !isValidCookieName(name) || hasControlChars(val) {
			continue
		}
		if c.Domain != "" && !isAllowedCookieDomain(c.Domain) {
			continue
		}
		domain := strings.TrimSpace(c.Domain)
		if domain == "" {
			domain = ".muse.ai"
		}
		path := strings.TrimSpace(c.Path)
		if path == "" {
			path = "/"
		}
		dedup[name] = StoredCookie{
			Name:   name,
			Value:  val,
			Domain: domain,
			Path:   path,
		}
	}

	if len(dedup) == 0 {
		return nil, errors.New("no valid muse.ai cookies found in input")
	}

	out := make([]StoredCookie, 0, len(dedup))
	for _, c := range dedup {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func parseJSONCookies(trimmed string) ([]StoredCookie, error) {
	if strings.HasPrefix(trimmed, "[") {
		var items []StoredCookie
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, errors.New("invalid JSON cookie array")
		}
		return items, nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return nil, errors.New("invalid JSON cookie object")
	}
	// Support {"cookies": [...]} wrapper or {"name": "value"} map.
	if rawList, ok := obj["cookies"]; ok {
		b, _ := json.Marshal(rawList)
		var items []StoredCookie
		if err := json.Unmarshal(b, &items); err == nil {
			return items, nil
		}
	}
	out := make([]StoredCookie, 0, len(obj))
	for k, v := range obj {
		if strVal, ok := v.(string); ok {
			out = append(out, StoredCookie{Name: k, Value: strVal})
		}
	}
	return out, nil
}

func parseHeaderOrLines(trimmed string) []StoredCookie {
	lines := strings.Split(trimmed, "\n")
	var out []StoredCookie
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if len(line) > 7 && strings.EqualFold(line[:7], "cookie:") {
			line = strings.TrimSpace(line[7:])
		}
		parts := strings.Split(line, ";")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			eq := strings.IndexByte(part, '=')
			if eq <= 0 {
				continue
			}
			name := strings.TrimSpace(part[:eq])
			val := strings.TrimSpace(part[eq+1:])
			out = append(out, StoredCookie{Name: name, Value: val})
		}
	}
	return out
}

// BuildCookieHeader serializes stored cookies into an HTTP Cookie header string.
func BuildCookieHeader(cookies []StoredCookie) string {
	if len(cookies) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if !isValidCookieName(c.Name) || hasControlChars(c.Value) {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// MergeSetCookies applies upstream Set-Cookie headers into an account's stored cookie slice.
func MergeSetCookies(existing []StoredCookie, setCookies []*http.Cookie) []StoredCookie {
	if len(setCookies) == 0 {
		return existing
	}
	m := make(map[string]StoredCookie, len(existing)+len(setCookies))
	for _, c := range existing {
		m[c.Name] = c
	}
	for _, sc := range setCookies {
		if sc == nil || !isValidCookieName(sc.Name) || hasControlChars(sc.Value) {
			continue
		}
		if sc.MaxAge < 0 || sc.Value == "" {
			delete(m, sc.Name)
			continue
		}
		domain := sc.Domain
		if domain == "" {
			domain = ".muse.ai"
		}
		if !isAllowedCookieDomain(domain) {
			continue
		}
		path := sc.Path
		if path == "" {
			path = "/"
		}
		m[sc.Name] = StoredCookie{
			Name:   sc.Name,
			Value:  sc.Value,
			Domain: domain,
			Path:   path,
		}
	}
	out := make([]StoredCookie, 0, len(m))
	for _, c := range m {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// CookieNames extracts masked metadata (cookie names only, never values).
func CookieNames(cookies []StoredCookie) []string {
	names := make([]string, 0, len(cookies))
	for _, c := range cookies {
		names = append(names, c.Name)
	}
	return names
}

func isAllowedCookieDomain(domain string) bool {
	d := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(domain, ".")))
	return d == "muse.ai" || strings.HasSuffix(d, ".muse.ai")
}

func isValidCookieName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		// RFC 6265 token chars (printable ASCII excluding separators)
		if c <= 0x20 || c >= 0x7f {
			return false
		}
		switch c {
		case '(', ')', '<', '>', '@', ',', ';', ':', '\\', '"', '/', '[', ']', '?', '=', '{', '}':
			return false
		}
	}
	return true
}

func hasControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}
