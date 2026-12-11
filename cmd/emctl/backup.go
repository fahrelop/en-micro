package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fahrelop/en-micro/internal/blob"
)

// backupUpload copies a pg_dump file to internet-map/backups/<name> and
// verifies size + sha256 by HEAD. Used by deploy/em-backup.sh.
func backupUpload(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: emctl backup-upload <file>")
	}
	path := args[0]
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	sha, _, err := blob.FileSHA256(path)
	if err != nil {
		return err
	}
	bs, err := blob.FromEnv(ctx)
	if err != nil {
		return err
	}
	key := "internet-map/backups/" + filepath.Base(path)
	if err := bs.PutFile(ctx, key, path, sha); err != nil {
		return err
	}
	size, gotSHA, err := bs.Head(ctx, key)
	if err != nil {
		return err
	}
	if size != fi.Size() || gotSHA != sha {
		return fmt.Errorf("backup verification failed: size %d/%d sha %s/%s", size, fi.Size(), gotSHA, sha)
	}
	fmt.Printf("backup uploaded and verified: %s/%s (%d bytes, sha256 %s)\n", bs.Bucket(), key, size, sha)
	return nil
}
