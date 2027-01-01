package bbolt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/util/contextutil"
)

type DB struct {
	db      *bolt.DB
	tempDir string
	ctx     context.Context
	cancel  context.CancelFunc
	signal  *contextutil.Signal
}

func Open(path string) (_ *DB, err error) {
	tempDir := ""
	var db *bolt.DB
	defer func() {
		if err != nil {
			if db != nil {
				err = errors.Join(err, db.Close())
			}
			if tempDir != "" {
				err = errors.Join(err, os.RemoveAll(tempDir))
			}
		}
	}()
	if path == "memory://" {
		path, err = os.MkdirTemp("", "otelfleet-bbolt-")
		if err != nil {
			return nil, err
		}
		tempDir = path
	} else if err = os.MkdirAll(path, 0o700); err != nil {
		return nil, err
	}
	filename := filepath.Join(path, "store.db")
	if _, err = os.Stat(filename); errors.Is(err, os.ErrNotExist) {
		entries, readErr := os.ReadDir(path)
		if readErr != nil {
			return nil, readErr
		}
		if len(entries) != 0 {
			return nil, fmt.Errorf("storage directory %q is not empty and has no store.db; configure a fresh storage directory for bbolt", path)
		}
	} else if err != nil {
		return nil, err
	}
	db, err = bolt.Open(filename, 0o600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucketIfNotExists([]byte("data")); err != nil {
			return err
		}
		_, err := tx.CreateBucketIfNotExists([]byte("changes"))
		return err
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &DB{db: db, tempDir: tempDir, ctx: ctx, cancel: cancel, signal: contextutil.NewSignal("storage-bbolt")}, nil
}

func (d *DB) Close() error {
	d.cancel()
	err := d.db.Close()
	if d.tempDir != "" {
		err = errors.Join(err, os.RemoveAll(d.tempDir))
	}
	return err
}
