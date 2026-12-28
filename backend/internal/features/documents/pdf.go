package documents

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"golang.org/x/text/unicode/norm"
)

// renderDPI is the resolution the model reads pages at. Below 200, it confuses Vietnamese accents.
const renderDPI = 200

// pdfiumPool is PDFium as WebAssembly, since the image has no C libraries. Compiling it takes seconds, so the first PDF
// does it. An uploaded PDF runs in there without access to the disk.
var pdfiumPool = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{
		MaxTotal: 2, // One to read uploads' metadata, one for the Processor.
		FSConfig: wazero.NewFSConfig(),
		Stdout:   io.Discard,
		Stderr:   io.Discard,
	})
})

// pdf is an open PDF. Only one goroutine may use it at a time.
type pdf struct {
	instance pdfium.Pdfium
	document references.FPDF_DOCUMENT
	pages    int
}

func openPDF(ctx context.Context, content io.ReadSeeker, size int64) (*pdf, error) {
	pool, err := pdfiumPool()
	if err != nil {
		return nil, err
	}
	instance, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, err
	}
	p := &pdf{instance: instance}
	opened, err := instance.OpenDocument(&requests.OpenDocument{FileReader: content, FileReaderSize: size})
	if err != nil {
		p.close()
		return nil, err
	}
	p.document = opened.Document
	count, err := instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: p.document})
	if err != nil {
		p.close()
		return nil, err
	}
	p.pages = count.PageCount
	return p, nil
}

// close frees the memory of everything opened with the instance.
func (p *pdf) close() { _ = p.instance.Close() }

// render draws a page, counted from 1, as a grayscale PNG.
func (p *pdf) render(page int) ([]byte, error) {
	out, err := p.instance.RenderToFile(&requests.RenderToFile{
		RenderPageInDPI: &requests.RenderPageInDPI{
			Page:        requests.Page{ByIndex: &requests.PageByIndex{Document: p.document, Index: page - 1}},
			DPI:         renderDPI,
			ImageFormat: requests.RenderImageFormatGrayscale,
		},
		OutputFormat: requests.RenderToFileOutputFormatPNG,
		OutputTarget: requests.RenderToFileOutputTargetBytes,
	})
	if err != nil {
		return nil, err
	}
	return *out.ImageBytes, nil
}

type pdfInfo struct {
	pages                  int
	title, author, creator string
	createdAt              *time.Time
}

func readInfo(ctx context.Context, content io.ReadSeeker, size int64) (pdfInfo, error) {
	p, err := openPDF(ctx, content, size)
	if err != nil {
		return pdfInfo{}, err
	}
	defer p.close()
	info := pdfInfo{pages: p.pages}
	meta, err := p.instance.GetMetaData(&requests.GetMetaData{Document: p.document})
	if err != nil {
		return pdfInfo{}, err
	}
	for _, tag := range meta.Tags {
		switch tag.Tag {
		case "Title":
			info.title = clean(tag.Value)
		case "Author":
			info.author = clean(tag.Value)
		case "Creator":
			info.creator = clean(tag.Value)
		case "CreationDate":
			info.createdAt = parsePDFDate(tag.Value)
		}
	}
	return info, nil
}

// parsePDFDate reads dates such as "D:20140819093000+07'00'", whose time zone is optional. Anything else is nil.
func parsePDFDate(value string) *time.Time {
	value = strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(value), "D:"), "'", "")
	for _, layout := range []string{"20060102150405Z0700", "20060102150405", "20060102"} {
		if t, err := time.Parse(layout, value); err == nil {
			return &t
		}
	}
	return nil
}

// clean makes text fit for PostgreSQL, which refuses NUL and broken UTF-8, and gives each accent one spelling.
func clean(text string) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
	return strings.TrimSpace(norm.NFC.String(text))
}
