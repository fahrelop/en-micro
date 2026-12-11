package dataset

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/store"
)

// MaxImportBytes bounds downloaded/uploaded sources.
const MaxImportBytes = 64 << 30

// Format of a source file.
type Format string

const (
	FormatTXT      Format = "txt"
	FormatCSV      Format = "csv"
	FormatVertices Format = "commoncrawl_vertices" // "<id>\t<reversed.host>" lines
)

// Preview is the head of a source file.
type Preview struct {
	Format          Format     `json:"format"`
	Compressed      bool       `json:"compressed"`
	Columns         []string   `json:"columns"`
	Rows            [][]string `json:"rows"`
	SuggestedColumn string     `json:"suggested_column"`
	sep             rune       // CSV separator detected from the raw lines
}

func open(path string) (io.ReadCloser, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	br := bufio.NewReaderSize(f, 1<<20)
	magic, _ := br.Peek(2)
	if len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			f.Close()
			return nil, true, err
		}
		return struct {
			io.Reader
			io.Closer
		}{skipBOM(bufio.NewReaderSize(gz, 1<<20)), f}, true, nil
	}
	return struct {
		io.Reader
		io.Closer
	}{skipBOM(br), f}, false, nil
}

// skipBOM drops a leading UTF-8 byte order mark (Excel CSV exports), which
// would otherwise glue itself to the first header or domain.
func skipBOM(br *bufio.Reader) *bufio.Reader {
	if b, _ := br.Peek(3); len(b) == 3 && b[0] == 0xef && b[1] == 0xbb && b[2] == 0xbf {
		br.Discard(3)
	}
	return br
}

// Detect guesses the format from a file name hint and the first lines.
func Detect(nameHint string, head []string) Format {
	n := strings.ToLower(nameHint)
	switch {
	case strings.Contains(n, "domain-vertices"):
		return FormatVertices
	case strings.HasSuffix(n, ".csv") || strings.HasSuffix(n, ".csv.gz"):
		return FormatCSV
	}
	commas := 0
	for _, l := range head {
		if strings.Contains(l, ",") || strings.Contains(l, ";") {
			commas++
		}
	}
	if len(head) > 0 && commas*2 >= len(head) {
		return FormatCSV
	}
	return FormatTXT
}

func csvReader(r io.Reader, sample string) *csv.Reader {
	c := csv.NewReader(r)
	if strings.Count(sample, ";") > strings.Count(sample, ",") {
		c.Comma = ';'
	}
	c.FieldsPerRecord = -1
	c.LazyQuotes = true
	c.ReuseRecord = true
	return c
}

// MakePreview reads up to 20 rows.
func MakePreview(path, nameHint string) (Preview, error) {
	rc, gz, err := open(path)
	if err != nil {
		return Preview{}, err
	}
	defer rc.Close()
	br := bufio.NewReader(rc)
	var head []string
	for len(head) < 21 {
		line, err := br.ReadString('\n')
		if line = strings.TrimRight(line, "\r\n"); line != "" {
			head = append(head, line)
		}
		if err != nil {
			break
		}
	}
	p := Preview{Format: Detect(nameHint, head), Compressed: gz}
	switch p.Format {
	case FormatCSV:
		c := csvReader(strings.NewReader(strings.Join(head, "\n")), strings.Join(head, "\n"))
		p.sep = c.Comma
		c.ReuseRecord = false
		recs, _ := c.ReadAll()
		if len(recs) == 0 {
			return p, errors.New("empty file")
		}
		header := recs[0]
		hasHeader := false
		for _, h := range header {
			if _, ok := Normalize(h); !ok {
				if _, err := strconv.Atoi(strings.TrimSpace(h)); err != nil {
					hasHeader = true
				}
			}
		}
		if hasHeader {
			p.Columns = header
			recs = recs[1:]
		} else {
			for i := range header {
				p.Columns = append(p.Columns, "column_"+strconv.Itoa(i+1))
			}
		}
		p.Rows = recs
		p.SuggestedColumn = suggest(p.Columns, recs)
	default:
		p.Columns = []string{"domain"}
		for _, l := range head[:min(20, len(head))] {
			p.Rows = append(p.Rows, []string{l})
		}
		p.SuggestedColumn = "domain"
	}
	return p, nil
}

func suggest(cols []string, rows [][]string) string {
	for _, want := range []string{"domain", "host", "hostname", "url", "site", "website"} {
		for _, c := range cols {
			if strings.EqualFold(strings.TrimSpace(c), want) {
				return c
			}
		}
	}
	best, bestScore := "", -1
	for i, c := range cols {
		score := 0
		for _, r := range rows {
			if i < len(r) {
				if _, ok := Normalize(r[i]); ok {
					score++
				}
			}
		}
		if score > bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

// Rows streams normalized hosts from a source; invalid counts rejected rows.
type Rows struct {
	next    func() (string, error)
	closer  io.Closer
	Invalid int64
	err     error
}

// OpenRows opens a source file for streaming. column selects a CSV column by
// header name or "column_N".
func OpenRows(path, nameHint, column string) (*Rows, error) {
	pv, err := MakePreview(path, nameHint)
	if err != nil {
		return nil, err
	}
	rc, _, err := open(path)
	if err != nil {
		return nil, err
	}
	r := &Rows{closer: rc}
	switch pv.Format {
	case FormatCSV:
		if column == "" {
			column = pv.SuggestedColumn
		}
		idx := -1
		for i, c := range pv.Columns {
			if c == column {
				idx = i
			}
		}
		if idx < 0 {
			rc.Close()
			return nil, fmt.Errorf("column %q not found", column)
		}
		c := csvReader(rc, "")
		c.Comma = pv.sep // must match the preview's detection
		skipHeader := !strings.HasPrefix(pv.Columns[0], "column_")
		r.next = func() (string, error) {
			rec, err := c.Read()
			if err != nil {
				return "", err
			}
			if skipHeader {
				skipHeader = false
				return "", nil
			}
			if idx < len(rec) {
				return rec[idx], nil
			}
			return "", nil
		}
	default:
		sc := bufio.NewScanner(rc)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		vertices := pv.Format == FormatVertices
		r.next = func() (string, error) {
			if !sc.Scan() {
				if sc.Err() != nil {
					return "", sc.Err()
				}
				return "", io.EOF
			}
			line := sc.Text()
			if vertices {
				if f := strings.Fields(line); len(f) >= 2 {
					return reverseHost(f[1]), nil
				}
				return "", nil
			}
			return line, nil
		}
	}
	return r, nil
}

func reverseHost(rev string) string {
	parts := strings.Split(rev, ".")
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, ".")
}

// Next returns the next valid host.
func (r *Rows) Next() (string, bool) {
	for {
		raw, err := r.next()
		if err != nil {
			if err != io.EOF {
				r.err = err
			}
			return "", false
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if h, ok := Normalize(raw); ok {
			return h, true
		}
		r.Invalid++
	}
}

// Close releases the source.
func (r *Rows) Close() error { return r.closer.Close() }

// Err returns the first read error.
func (r *Rows) Err() error { return r.err }

// Importer loads sources into datasets and stores normalized lists.
type Importer struct {
	Store   *store.Store
	Blob    blob.Store
	TempDir string
	sem     chan struct{}
}

// NewImporter allows `parallel` concurrent imports.
func NewImporter(st *store.Store, b blob.Store, tempDir string, parallel int) *Importer {
	if parallel <= 0 {
		parallel = 2
	}
	os.MkdirAll(tempDir, 0o750)
	return &Importer{Store: st, Blob: b, TempDir: tempDir, sem: make(chan struct{}, parallel)}
}

// ImportFile loads a local source file (removed afterwards) into dataset ds.
// It always leaves the dataset "ready" or "failed".
func (im *Importer) ImportFile(ctx context.Context, ds store.Dataset, path, nameHint, column string) {
	im.sem <- struct{}{}
	defer func() { <-im.sem }()
	defer os.Remove(path)
	if err := im.importFile(ctx, ds, path, nameHint, column); err != nil {
		im.Store.DatasetFailed(context.WithoutCancel(ctx), ds.ID, err)
	}
}

func (im *Importer) importFile(ctx context.Context, ds store.Dataset, path, nameHint, column string) error {
	rows, err := OpenRows(path, nameHint, column)
	if err != nil {
		return err
	}
	defer rows.Close()
	kept, dupes, err := im.Store.LoadDomains(ctx, ds.ID, rows.Next)
	if err != nil {
		return err
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	if kept == 0 {
		return errors.New("no valid domains found")
	}
	// Store the normalized list: gzip, content-addressed, verified.
	out, err := os.CreateTemp(im.TempDir, "norm-*.txt.gz")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	gz, _ := gzip.NewWriterLevel(out, gzip.BestSpeed)
	bw := bufio.NewWriterSize(gz, 1<<20)
	err = im.Store.IterDomains(ctx, ds.ID, func(h string) error {
		bw.WriteString(h)
		return bw.WriteByte('\n')
	})
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = gz.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	name := safeName(ds.Name) + ".txt.gz"
	rec, err := blob.UploadVerified(ctx, im.Blob, blob.DatasetPrefix, out.Name(), name)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	return im.Store.DatasetStored(ctx, ds.ID, kept, dupes, rows.Invalid, rec.Bytes, rec.SHA256, rec.Key)
}

func safeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		out = "dataset"
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

// SaveTemp copies r (at most MaxImportBytes) into a temp file.
func (im *Importer) SaveTemp(r io.Reader, suffix string) (string, error) {
	f, err := os.CreateTemp(im.TempDir, "src-*"+filepath.Ext(suffix))
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(r, MaxImportBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxImportBytes {
		err = errors.New("source exceeds 64 GiB limit")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// ImportObject downloads a stored object (verifying its manifest when one
// exists) and imports it.
func (im *Importer) ImportObject(ctx context.Context, ds store.Dataset, key string) {
	path, err := im.fetchObject(ctx, key)
	if err != nil {
		im.Store.DatasetFailed(context.WithoutCancel(ctx), ds.ID, err)
		return
	}
	im.ImportFile(ctx, ds, path, key, "")
}

func (im *Importer) fetchObject(ctx context.Context, key string) (string, error) {
	r, err := im.Blob.Get(ctx, key)
	if err != nil {
		return "", err
	}
	path, err := im.SaveTemp(r, key)
	r.Close()
	if err != nil {
		return "", err
	}
	// Content-addressed keys carry their SHA-256: verify it.
	parts := strings.Split(strings.TrimPrefix(key, blob.DatasetPrefix), "/")
	if len(parts) == 2 && len(parts[0]) == 64 {
		sha, _, err := blob.FileSHA256(path)
		if err != nil || sha != parts[0] {
			os.Remove(path)
			return "", fmt.Errorf("object checksum does not match its content address")
		}
	}
	return path, nil
}

// ImportURL downloads a third-party list over HTTP(S) and imports it.
func (im *Importer) ImportURL(ctx context.Context, ds store.Dataset, rawURL string) {
	path, err := im.download(ctx, rawURL)
	if err != nil {
		im.Store.DatasetFailed(context.WithoutCancel(ctx), ds.ID, err)
		return
	}
	im.ImportFile(ctx, ds, path, rawURL, "")
}

func (im *Importer) download(ctx context.Context, rawURL string) (string, error) {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return "", errors.New("only http(s) URLs are supported")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	return im.SaveTemp(resp.Body, rawURL)
}

// IsGzip reports whether b starts with the gzip magic.
func IsGzip(b []byte) bool { return bytes.HasPrefix(b, []byte{0x1f, 0x8b}) }
