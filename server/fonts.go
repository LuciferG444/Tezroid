package server

import (
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// Font is a font file that the reader added.
type Font struct {
	File   string `json:"file"`
	Family string `json:"family"`
	Bold   bool   `json:"bold"`
	Italic bool   `json:"italic"`
	Vary   bool   `json:"vary"` // holds every weight
}

var fontKinds = map[string]string{"\x00\x01\x00\x00": ".ttf", "true": ".ttf", "OTTO": ".otf", "wOFF": ".woff", "wOF2": ".woff2"}

var (
	fontStyle = regexp.MustCompile(`(?i)[-_ ]*\b(regular|italic|oblique|bold|bolditalic|roman|variablefont.*|wght|vf)\b`)
	fontSafe  = regexp.MustCompile(`[^\p{L}\p{M}\p{N} ._-]+`)
)

func (s *Server) fontDir() string { return filepath.Join(s.dir, "fonts") }

// readFont tells what is in a font file. The name comes from the font itself,
// or from the name of the file when the font is compressed.
func readFont(file string, data []byte) (Font, string, error) {
	if len(data) < 12 {
		return Font{}, "", errors.New("this file is not a font")
	}
	kind := fontKinds[string(data[:4])]
	if kind == "" {
		if string(data[:4]) == "ttcf" {
			return Font{}, "", errors.New("this file holds several fonts in one. Choose a TTF, OTF, WOFF or WOFF2 file")
		}
		return Font{}, "", errors.New("this file is not a font. Choose a TTF, OTF, WOFF or WOFF2 file")
	}
	base := strings.TrimSuffix(filepath.Base(strings.ReplaceAll(file, `\`, "/")), filepath.Ext(file))
	low := strings.ToLower(base)
	f := Font{Bold: strings.Contains(low, "bold") && !strings.Contains(low, "semibold"), Italic: strings.Contains(low, "italic") || strings.Contains(low, "oblique")}
	if kind == ".ttf" || kind == ".otf" {
		x, err := sfnt.Parse(data)
		if err != nil {
			return Font{}, "", errors.New("this font file is damaged")
		}
		get := func(ids ...sfnt.NameID) string {
			for _, id := range ids {
				if n, err := x.Name(nil, id); err == nil && strings.TrimSpace(n) != "" {
					return strings.TrimSpace(n)
				}
			}
			return ""
		}
		f.Family = get(sfnt.NameIDTypographicFamily, sfnt.NameIDFamily)
		if sub := strings.ToLower(get(sfnt.NameIDTypographicSubfamily, sfnt.NameIDSubfamily)); sub != "" {
			f.Bold = strings.Contains(sub, "bold") && !strings.Contains(sub, "semi")
			f.Italic = strings.Contains(sub, "italic") || strings.Contains(sub, "oblique")
		}
		// The table directory names "fvar" when the weight can vary.
		n := int(data[4])<<8 | int(data[5])
		for i := 0; i < n && 12+16*i+4 <= len(data); i++ {
			if string(data[12+16*i:12+16*i+4]) == "fvar" {
				f.Vary = true
			}
		}
	} else {
		f.Vary = strings.Contains(low, "variable") || strings.Contains(low, "wght")
	}
	if f.Family == "" {
		f.Family = strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(fontStyle.ReplaceAllString(base, "")))
	}
	f.Family = strings.TrimSpace(fontSafe.ReplaceAllString(f.Family, ""))
	if f.Family == "" {
		f.Family = "My font"
	}
	return f, kind, nil
}

func (s *Server) fonts() []Font {
	out := []Font{}
	list, _ := os.ReadDir(s.fontDir())
	for _, e := range list {
		data, err := os.ReadFile(filepath.Join(s.fontDir(), e.Name()))
		if err != nil {
			continue
		}
		if f, _, err := readFont(e.Name(), data); err == nil {
			f.File = e.Name()
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Family) < strings.ToLower(out[j].Family) })
	return out
}

func (s *Server) fontRoutes() {
	s.get("/api/fonts", func(*http.Request) (any, error) { return s.fonts(), nil })
	post(s, "/api/fonts/add", func(v struct{ Name, Data string }) (any, error) {
		data, err := base64.StdEncoding.DecodeString(v.Data)
		if err != nil {
			return nil, errors.New("the font could not be read")
		}
		f, kind, err := readFont(v.Name, data)
		if err != nil {
			return nil, err
		}
		name := f.Family
		if f.Vary {
			name += " Variable"
		}
		if f.Bold {
			name += " Bold"
		}
		if f.Italic {
			name += " Italic"
		}
		f.File = name + kind
		if err := os.MkdirAll(s.fontDir(), 0o700); err != nil {
			return nil, err
		}
		return f, os.WriteFile(filepath.Join(s.fontDir(), f.File), data, 0o600)
	})
	post(s, "/api/fonts/delete", func(v struct{ Family string }) (any, error) {
		for _, f := range s.fonts() {
			if f.Family == v.Family {
				if err := os.Remove(filepath.Join(s.fontDir(), f.File)); err != nil {
					return nil, err
				}
			}
		}
		return ok{}, nil
	})
	s.mux.HandleFunc("GET /font/{file}", func(w http.ResponseWriter, r *http.Request) {
		n := r.PathValue("file")
		if n != filepath.Base(n) || strings.ContainsAny(n, `/\:`) || strings.HasPrefix(n, ".") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/"+strings.TrimPrefix(filepath.Ext(n), "."))
		http.ServeFile(w, r, filepath.Join(s.fontDir(), n))
	})
}
