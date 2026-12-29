// Package pdf turns a PDF into an EPUB, so a novel saved as PDF reads like any
// other: the text flows, page headers are gone and paragraphs are whole again.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// CacheDir keeps the prepared PDF engine, so only the first PDF waits for it.
var CacheDir string

// Done and Total count the pages of the PDF being opened, for the window.
var Done, Total atomic.Int64

type span struct {
	text         string
	bold, italic bool
}

// line is one printed line, or a picture. Distances are in points from the top.
type line struct {
	page       int
	l, t, r, b float64
	size       float64
	spans      []span
	text       string
	img        []byte
}

type page struct {
	w, h  float64
	lines []line
	chars int
}

type mark struct {
	title       string
	page, level int
}

type doc struct {
	pages         []page
	marks         []mark
	title, author string
	cover         []byte
}

var errPassword = errors.New("this PDF is password protected. Save a copy without the password first")

// read collects text and pictures with several engines at once.
func read(data []byte) (*doc, error) {
	Done.Store(0)
	Total.Store(-1) // still starting
	defer Total.CompareAndSwap(-1, 0)
	ctx := context.Background()
	cfg := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if CacheDir != "" {
		if c, err := wazero.NewCompilationCacheWithDir(CacheDir); err == nil {
			defer c.Close(ctx)
			cfg = cfg.WithCompilationCache(c)
		}
	}
	workers := min(max(runtime.NumCPU()-1, 1), 4)
	pool, err := webassembly.Init(webassembly.Config{MinIdle: 0, MaxIdle: workers, MaxTotal: workers, RuntimeConfig: cfg})
	if err != nil {
		return nil, errors.New("the PDF reader could not start: " + err.Error())
	}
	defer pool.Close()

	open := func() (pdfium.Pdfium, references.FPDF_DOCUMENT, error) {
		p, err := pool.GetInstance(time.Minute)
		if err != nil {
			return nil, "", err
		}
		o, err := p.OpenDocument(&requests.OpenDocument{File: &data})
		if err != nil {
			p.Close()
			if strings.Contains(strings.ToLower(err.Error()), "password") {
				return nil, "", errPassword
			}
			return nil, "", errors.New("this file is not a valid PDF, or it is damaged")
		}
		return p, o.Document, nil
	}
	first, id, err := open()
	if err != nil {
		return nil, err
	}
	defer first.Close()
	c, err := first.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: id})
	if err != nil || c.PageCount == 0 {
		return nil, errors.New("this PDF has no pages")
	}
	n := c.PageCount
	Total.Store(int64(n))
	d := &doc{pages: make([]page, n)}
	d.info(first, id)

	var next atomic.Int64
	work := func(p pdfium.Pdfium, id references.FPDF_DOCUMENT) {
		for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
			d.pages[i] = readPage(p, id, i)
			Done.Add(1)
		}
	}
	var wg sync.WaitGroup
	for range min(workers, n/40+1) - 1 {
		wg.Go(func() {
			if p, id, err := open(); err == nil {
				defer p.Close()
				work(p, id)
			}
		})
	}
	work(first, id)
	wg.Wait()
	d.cover = picture(first, id, 0, nil, 900)
	return d, nil
}

func (d *doc) info(p pdfium.Pdfium, id references.FPDF_DOCUMENT) {
	if m, err := p.GetMetaData(&requests.GetMetaData{Document: id}); err == nil {
		for _, t := range m.Tags {
			switch v := strings.Join(strings.Fields(strings.Trim(t.Value, "\x00")), " "); t.Tag {
			case "Title":
				d.title = v
			case "Author":
				d.author = v
			}
		}
	}
	b, err := p.GetBookmarks(&requests.GetBookmarks{Document: id})
	if err != nil {
		return
	}
	var walk func([]responses.GetBookmarksBookmark, int)
	walk = func(l []responses.GetBookmarksBookmark, level int) {
		for _, x := range l {
			at := x.DestInfo
			if at == nil && x.ActionInfo != nil {
				at = x.ActionInfo.DestInfo
			}
			t := strings.Join(strings.Fields(strings.Trim(x.Title, "\x00")), " ")
			if at != nil && t != "" && at.PageIndex >= 0 && at.PageIndex < len(d.pages) {
				d.marks = append(d.marks, mark{t, at.PageIndex, level})
			}
			if level < 2 {
				walk(x.Children, level+1)
			}
		}
	}
	walk(b.Bookmarks, 0)
}

func readPage(p pdfium.Pdfium, id references.FPDF_DOCUMENT, i int) (out page) {
	ref := requests.Page{ByIndex: &requests.PageByIndex{Document: id, Index: i}}
	s, err := p.GetPageSize(&requests.GetPageSize{Page: ref})
	if err != nil {
		return
	}
	out.w, out.h = s.Width, s.Height
	if t, err := p.GetPageTextStructured(&requests.GetPageTextStructured{Page: ref, Mode: requests.GetPageTextStructuredModeRects, CollectFontInformation: true}); err == nil {
		out.lines = toLines(i, out.h, t.Rects)
	}
	for _, l := range out.lines {
		out.chars += len([]rune(l.text))
	}
	pics := pictures(p, ref, out.w, out.h)
	if out.chars < 30 && len(pics) > 0 {
		// A cover, a full page illustration or a scan: keep the page as it looks.
		if img := picture(p, id, i, nil, 1300); img != nil {
			out.lines = []line{{page: i, r: out.w, b: out.h, img: img}}
		}
		return
	}
	for _, q := range pics {
		if (q.r-q.l)*(q.b-q.t) > .85*out.w*out.h {
			continue // the page itself, behind recognised text
		}
		if img := picture(p, id, i, &q, 1300); img != nil {
			q.page, q.img = i, img
			at := len(out.lines)
			for k, l := range out.lines {
				if l.t >= (q.t+q.b)/2 {
					at = k
					break
				}
			}
			out.lines = append(out.lines[:at], append([]line{q}, out.lines[at:]...)...)
		}
	}
	return
}

// pictures finds images worth keeping and skips rules and small ornaments.
func pictures(p pdfium.Pdfium, ref requests.Page, w, h float64) []line {
	c, err := p.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: ref})
	if err != nil {
		return nil
	}
	var out []line
	for i := range min(c.Count, 4000) {
		o, err := p.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: ref, Index: i})
		if err != nil {
			continue
		}
		t, err := p.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o.PageObject})
		if err != nil || t.Type != enums.FPDF_PAGEOBJ_IMAGE && t.Type != enums.FPDF_PAGEOBJ_FORM {
			continue
		}
		b, err := p.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o.PageObject})
		if err != nil {
			continue
		}
		q := line{l: max(float64(b.Left), 0), r: min(float64(b.Right), w), t: max(h-float64(b.Top), 0), b: min(h-float64(b.Bottom), h)}
		area := (q.r - q.l) * (q.b - q.t) / (w * h)
		if q.r-q.l < 40 || q.b-q.t < 40 || area < .03 || t.Type == enums.FPDF_PAGEOBJ_FORM && area < .5 {
			continue
		}
		// Large pictures are often stored as strips: join the ones that touch.
		joined := false
		for k := range out {
			if o := &out[k]; q.l < o.r+2 && q.r > o.l-2 && q.t < o.b+2 && q.b > o.t-2 {
				o.l, o.r, o.t, o.b, joined = min(o.l, q.l), max(o.r, q.r), min(o.t, q.t), max(o.b, q.b), true
				break
			}
		}
		if !joined {
			out = append(out, q)
		}
	}
	return out
}

// picture renders a page, or a part of it, as JPEG.
func picture(p pdfium.Pdfium, id references.FPDF_DOCUMENT, i int, part *line, width int) []byte {
	r, err := p.RenderPageInPixels(&requests.RenderPageInPixels{Width: width, Height: width * 2, Page: requests.Page{ByIndex: &requests.PageByIndex{Document: id, Index: i}}})
	if err != nil {
		return nil
	}
	defer r.Cleanup()
	img := r.Result.Image
	if img == nil {
		return nil
	}
	var src image.Image = img
	if part != nil {
		s, err := p.GetPageSize(&requests.GetPageSize{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: id, Index: i}}})
		if err != nil {
			return nil
		}
		k := float64(img.Bounds().Dx()) / s.Width
		src = img.SubImage(image.Rect(int(part.l*k), int(part.t*k), int(math.Ceil(part.r*k)), int(math.Ceil(part.b*k))).Intersect(img.Bounds()))
	}
	if src.Bounds().Empty() {
		return nil
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, src, &jpeg.Options{Quality: 82}) != nil {
		return nil
	}
	return b.Bytes()
}
