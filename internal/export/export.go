// Package export publishes verified WordPress snapshots to object storage.
//
// Layout (compatible with the earlier deployment's importer and consumers):
//
//	internet-map/datasets/<sha>/wordpress-all-time.txt.gz        verified hosts, one per line
//	internet-map/wordpress/all-time/<source_id>/<sha>.jsonl.gz   all inventory rows with evidence
//	internet-map/wordpress/all-time/<source_id>/latest.json      pointer to the newest snapshot
package export

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/store"
)

// KindWordPress is the all-time WordPress snapshot.
const KindWordPress = "wordpress-all-time"

// Exporter runs snapshot exports.
type Exporter struct {
	Store   *store.Store
	Blob    blob.Store
	TempDir string
}

// Latest is the pointer object.
type Latest struct {
	Format    string       `json:"format"`
	SourceID  string       `json:"source_id"`
	ExportID  string       `json:"export_id"`
	Domains   int64        `json:"domains"`
	Hosts     blob.Receipt `json:"hosts"`
	Details   blob.Receipt `json:"details"`
	CreatedAt time.Time    `json:"created_at"`
}

// SourceID returns this deployment's persistent id, creating it once, so two
// deployments never overwrite each other's latest pointer.
func (e *Exporter) SourceID(ctx context.Context) (string, error) {
	var id string
	if err := e.Store.GetJSON(ctx, "source_id", &id); err != nil {
		return "", err
	}
	if id == "" {
		id = store.NewID("src")
		if err := e.Store.PutJSON(ctx, "source_id", id); err != nil {
			return "", err
		}
	}
	return id, nil
}

// Run performs one export; the export row ends "verified" or "failed".
func (e *Exporter) Run(ctx context.Context, ex store.Export) {
	domains, rec, err := e.run(ctx, ex)
	if err != nil {
		e.Store.FinishExport(context.WithoutCancel(ctx), ex.ID, 0, 0, "", "", err)
		return
	}
	e.Store.FinishExport(context.WithoutCancel(ctx), ex.ID, domains, rec.Bytes, rec.SHA256, rec.Key, nil)
}

type gzFile struct {
	f  *os.File
	gz *gzip.Writer
	w  *bufio.Writer
}

func newGz(dir, pattern string) (*gzFile, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.DefaultCompression)
	return &gzFile{f: f, gz: gz, w: bufio.NewWriterSize(gz, 1<<20)}, nil
}

func (g *gzFile) close() error {
	err := g.w.Flush()
	if e := g.gz.Close(); err == nil {
		err = e
	}
	if e := g.f.Close(); err == nil {
		err = e
	}
	return err
}

func (e *Exporter) run(ctx context.Context, ex store.Export) (int64, blob.Receipt, error) {
	src, err := e.SourceID(ctx)
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	os.MkdirAll(e.TempDir, 0o750)
	hosts, err := newGz(e.TempDir, "wp-hosts-*.txt.gz")
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	defer os.Remove(hosts.f.Name())
	details, err := newGz(e.TempDir, "wp-details-*.jsonl.gz")
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	defer os.Remove(details.f.Name())
	var verified int64
	enc := json.NewEncoder(details.w)
	// One repeatable-read snapshot feeds both files.
	err = e.Store.IterWordPress(ctx, store.WPFilter{}, func(r store.WPRow) error {
		if r.Verdict == "verified" {
			verified++
			hosts.w.WriteString(r.Host)
			hosts.w.WriteByte('\n')
		}
		return enc.Encode(r)
	})
	if e1, e2 := hosts.close(), details.close(); err == nil {
		err = errors.Join(e1, e2)
	}
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	if verified == 0 {
		return 0, blob.Receipt{}, errors.New("inventory has no verified WordPress hosts yet; nothing published")
	}
	hostRec, err := blob.UploadVerified(ctx, e.Blob, blob.DatasetPrefix, hosts.f.Name(), "wordpress-all-time.txt.gz")
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	detRec, err := blob.UploadVerified(ctx, e.Blob, "internet-map/wordpress/all-time/"+src+"/details", details.f.Name(), "wordpress-all-time.jsonl.gz")
	if err != nil {
		return 0, blob.Receipt{}, err
	}
	// Full read-back: the snapshot is only "verified" if the stored bytes hash correctly.
	if err := blob.VerifyObject(ctx, e.Blob, hostRec.Key, hostRec.SHA256); err != nil {
		return 0, blob.Receipt{}, err
	}
	if err := blob.VerifyObject(ctx, e.Blob, detRec.Key, detRec.SHA256); err != nil {
		return 0, blob.Receipt{}, err
	}
	latest, _ := json.MarshalIndent(Latest{Format: "en-micro-wordpress-latest-v1", SourceID: src, ExportID: ex.ID, Domains: verified,
		Hosts: hostRec, Details: detRec, CreatedAt: time.Now().UTC()}, "", "  ")
	if err := e.Blob.PutBytes(ctx, "internet-map/wordpress/all-time/"+src+"/latest.json", latest, "application/json"); err != nil {
		return 0, blob.Receipt{}, err
	}
	return verified, hostRec, nil
}
