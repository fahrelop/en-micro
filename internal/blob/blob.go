// Package blob stores datasets and exports in S3 (or a local directory for
// development), using the content-addressed layout and manifest format of the
// earlier Internet Map deployment so existing objects stay importable:
//
//	internet-map/datasets/<sha256>/<name>
//	internet-map/datasets/<sha256>/<name>.manifest.json   {"format":"internet-map-dataset-v1",...}
package blob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// DatasetPrefix is where dataset objects live.
const DatasetPrefix = "internet-map/datasets/"

// ManifestFormat identifies dataset manifests.
const ManifestFormat = "internet-map-dataset-v1"

// Object is a listed object.
type Object struct {
	Key          string    `json:"key"`
	Size         int64     `json:"bytes"`
	LastModified time.Time `json:"last_modified"`
}

// Store is an object store.
type Store interface {
	Bucket() string
	PutFile(ctx context.Context, key, path, sha string) error
	PutBytes(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Head(ctx context.Context, key string) (size int64, sha string, err error)
	List(ctx context.Context, prefix, cursor string, max int) ([]Object, string, error)
}

// ErrNotFound is returned for missing objects.
var ErrNotFound = errors.New("object not found")

// Receipt proves a verified upload (same fields as the old Python uploader).
type Receipt struct {
	Format      string  `json:"format"`
	Bucket      string  `json:"bucket"`
	Key         string  `json:"key"`
	SHA256      string  `json:"sha256"`
	Bytes       int64   `json:"bytes"`
	VersionID   *string `json:"version_id"`
	ManifestKey string  `json:"manifest_key,omitempty"`
}

// FileSHA256 hashes a file.
func FileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// UploadVerified uploads path under prefix/<sha256>/<name>, verifies size and
// checksum metadata, then writes and reads back a manifest. Identical content
// is not uploaded twice.
func UploadVerified(ctx context.Context, st Store, prefix, path, name string) (Receipt, error) {
	sha, size, err := FileSHA256(path)
	if err != nil {
		return Receipt{}, err
	}
	key := strings.TrimSuffix(prefix, "/") + "/" + sha + "/" + name
	rec := Receipt{Format: ManifestFormat, Bucket: st.Bucket(), Key: key, SHA256: sha, Bytes: size, ManifestKey: key + ".manifest.json"}
	if rs, rsha, err := st.Head(ctx, key); err == nil && rs == size && rsha == sha {
		return rec, nil // already stored
	}
	if err := st.PutFile(ctx, key, path, sha); err != nil {
		return Receipt{}, fmt.Errorf("upload: %w", err)
	}
	rs, rsha, err := st.Head(ctx, key)
	if err != nil || rs != size || rsha != sha {
		return Receipt{}, fmt.Errorf("upload verification failed for %s", key)
	}
	manifest := rec
	manifest.ManifestKey = ""
	payload, _ := json.Marshal(manifest)
	if err := st.PutBytes(ctx, rec.ManifestKey, payload, "application/json"); err != nil {
		return Receipt{}, err
	}
	r, err := st.Get(ctx, rec.ManifestKey)
	if err != nil {
		return Receipt{}, err
	}
	back, err := io.ReadAll(io.LimitReader(r, 1<<16))
	r.Close()
	if err != nil || !bytes.Equal(back, payload) {
		return Receipt{}, errors.New("manifest read-back mismatch")
	}
	return rec, nil
}

// VerifyObject downloads key and checks its SHA-256 against want.
func VerifyObject(ctx context.Context, st Store, key, want string) error {
	r, err := st.Get(ctx, key)
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("checksum mismatch for %s: got %s", key, got)
	}
	return nil
}

// ---------- S3 ----------

// S3Config configures S3 or an S3-compatible service (MinIO, DO Spaces).
type S3Config struct {
	Bucket, Region, Endpoint string
	AccessKey, SecretKey     string // optional; default AWS credential chain
}

type s3Store struct {
	bucket   string
	client   *s3.Client
	uploader *manager.Uploader
	sse      bool
}

// NewS3 creates an S3 Store.
func NewS3(ctx context.Context, c S3Config) (Store, error) {
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(c.Region)}
	if c.AccessKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, "")))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &s3Store{bucket: c.Bucket, client: client, uploader: manager.NewUploader(client, func(u *manager.Uploader) {
		u.PartSize = 64 << 20
		u.Concurrency = 4
	}), sse: c.Endpoint == ""}, nil
}

func (s *s3Store) Bucket() string { return s.bucket }

func (s *s3Store) PutFile(ctx context.Context, key, path, sha string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in := &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, Body: f, Metadata: map[string]string{"sha256": sha}}
	if s.sse {
		in.ServerSideEncryption = types.ServerSideEncryptionAes256
	}
	_, err = s.uploader.Upload(ctx, in)
	return err
}

func (s *s3Store) PutBytes(ctx context.Context, key string, data []byte, ct string) error {
	in := &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, Body: bytes.NewReader(data), ContentType: &ct}
	if s.sse {
		in.ServerSideEncryption = types.ServerSideEncryptionAes256
	}
	_, err := s.client.PutObject(ctx, in)
	return err
}

func (s *s3Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		var nsk *types.NoSuchKey
		if errors.As(err, &nsk) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out.Body, nil
}

func (s *s3Store) Head(ctx context.Context, key string) (int64, string, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		var nf *types.NotFound
		if errors.As(err, &nf) {
			return 0, "", ErrNotFound
		}
		return 0, "", err
	}
	return aws.ToInt64(out.ContentLength), out.Metadata["sha256"], nil
}

func (s *s3Store) List(ctx context.Context, prefix, cursor string, max int) ([]Object, string, error) {
	in := &s3.ListObjectsV2Input{Bucket: &s.bucket, Prefix: &prefix, MaxKeys: aws.Int32(int32(max))}
	if cursor != "" {
		in.ContinuationToken = &cursor
	}
	out, err := s.client.ListObjectsV2(ctx, in)
	if err != nil {
		return nil, "", err
	}
	objs := make([]Object, 0, len(out.Contents))
	for _, o := range out.Contents {
		objs = append(objs, Object{Key: aws.ToString(o.Key), Size: aws.ToInt64(o.Size), LastModified: aws.ToTime(o.LastModified)})
	}
	return objs, aws.ToString(out.NextContinuationToken), nil
}

// ---------- local directory (development) ----------

type dirStore struct{ root string }

// NewDir creates a Store backed by a local directory.
func NewDir(root string) (Store, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, err
	}
	return &dirStore{root: root}, nil
}

func (d *dirStore) Bucket() string { return "local:" + d.root }

func (d *dirStore) path(key string) (string, error) {
	clean := filepath.Clean("/" + key)
	if clean != "/"+key {
		return "", fmt.Errorf("invalid key %q", key)
	}
	return filepath.Join(d.root, clean), nil
}

func (d *dirStore) PutFile(_ context.Context, key, path, sha string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	if err := d.PutBytes(context.Background(), key, data, ""); err != nil {
		return err
	}
	p, _ := d.path(key)
	return os.WriteFile(p+".sha256", []byte(sha), 0o640)
}

func (d *dirStore) PutBytes(_ context.Context, key string, data []byte, _ string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp := p + ".partial"
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (d *dirStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := d.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

func (d *dirStore) Head(_ context.Context, key string) (int64, string, error) {
	p, err := d.path(key)
	if err != nil {
		return 0, "", err
	}
	fi, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	sha, _ := os.ReadFile(p + ".sha256")
	return fi.Size(), string(sha), nil
}

func (d *dirStore) List(_ context.Context, prefix, cursor string, max int) ([]Object, string, error) {
	var all []Object
	filepath.WalkDir(d.root, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(p, ".sha256") || strings.HasSuffix(p, ".partial") {
			return nil
		}
		key := strings.TrimPrefix(filepath.ToSlash(strings.TrimPrefix(p, d.root)), "/")
		if strings.HasPrefix(key, prefix) && key > cursor {
			fi, _ := e.Info()
			all = append(all, Object{Key: key, Size: fi.Size(), LastModified: fi.ModTime()})
		}
		return nil
	})
	sort.Slice(all, func(i, j int) bool { return all[i].Key < all[j].Key })
	next := ""
	if len(all) > max {
		all = all[:max]
		next = all[max-1].Key
	}
	return all, next, nil
}

// Delete removes an object (used by preflight to clean its probe object).
// It is not part of Store: nothing in the data path deletes objects.
func Delete(ctx context.Context, s Store, key string) error {
	switch v := s.(type) {
	case *s3Store:
		_, err := v.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(v.bucket), Key: aws.String(key)})
		return err
	case *dirStore:
		p, err := v.path(key)
		if err != nil {
			return err
		}
		return os.Remove(p)
	}
	return errors.New("delete not supported by this store")
}

// FromEnv opens the store the controller uses, from its environment:
// EM_STORAGE=local (+ EM_STORAGE_DIR) or S3 via EM_S3_* (REMOTION_AWS_*
// accepted for compatibility with the old deployment).
func FromEnv(ctx context.Context) (Store, error) {
	env := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	if env("EM_STORAGE", "s3") == "local" {
		return NewDir(env("EM_STORAGE_DIR", "./data/objects"))
	}
	return NewS3(ctx, S3Config{
		Bucket:    env("EM_S3_BUCKET", "remotionlambda-datasets-web"),
		Region:    env("EM_S3_REGION", "us-east-2"),
		Endpoint:  os.Getenv("EM_S3_ENDPOINT"),
		AccessKey: env("EM_S3_ACCESS_KEY", os.Getenv("REMOTION_AWS_ACCESS_KEY_ID")),
		SecretKey: env("EM_S3_SECRET_KEY", os.Getenv("REMOTION_AWS_SECRET_ACCESS_KEY")),
	})
}
