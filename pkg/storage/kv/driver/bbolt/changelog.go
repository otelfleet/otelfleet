package bbolt

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strings"

	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelfleet/pkg/storage/kv"
)

const (
	opModify byte = 0
	opDelete byte = 1
)

type change struct {
	version uint64
	event   kv.WatchEvent
}

func (k *prefixedKV) appendChange(tx *bolt.Tx, op byte, key string) error {
	parent := tx.Bucket([]byte("changes"))
	bucket, err := parent.CreateBucketIfNotExists(k.key(""))
	if err != nil {
		return err
	}
	if parent.Sequence() == math.MaxUint64 {
		return errors.New("change version overflow")
	}
	version, err := parent.NextSequence()
	if err != nil {
		return err
	}
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, version)
	record := make([]byte, 1+len(key))
	record[0] = op
	copy(record[1:], key)
	return bucket.Put(encoded, record)
}

func (k *prefixedKV) currentVersion() (uint64, error) {
	var version uint64
	err := k.db.db.View(func(tx *bolt.Tx) error { version = tx.Bucket([]byte("changes")).Sequence(); return nil })
	return version, err
}

func (k *prefixedKV) changesSince(ctx context.Context, from uint64) ([]change, error) {
	changes := []change{}
	err := k.db.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("changes")).Bucket(k.key(""))
		if bucket == nil || from == math.MaxUint64 {
			return nil
		}
		encoded := make([]byte, 8)
		binary.BigEndian.PutUint64(encoded, from+1)
		cursor := bucket.Cursor()
		for version, record := cursor.Seek(encoded); version != nil; version, record = cursor.Next() {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(version) != 8 || len(record) == 0 || (record[0] != opModify && record[0] != opDelete) {
				return errors.New("malformed change record")
			}
			changes = append(changes, change{version: binary.BigEndian.Uint64(version), event: kv.WatchEvent{Key: string(record[1:]), Deleted: record[0] == opDelete}})
		}
		return nil
	})
	return changes, err
}

func (k *prefixedKV) drainChanges(ctx context.Context, out chan<- kv.WatchEvent, prefix string, cursor uint64) (uint64, error) {
	changes, err := k.changesSince(ctx, cursor)
	if err != nil {
		return cursor, err
	}
	for _, change := range changes {
		cursor = change.version
		if !matchesWatchPrefix(prefix, change.event.Key) {
			continue
		}
		select {
		case out <- change.event:
		case <-ctx.Done():
			return cursor, ctx.Err()
		case <-k.db.ctx.Done():
			return cursor, k.db.ctx.Err()
		}
	}
	return cursor, nil
}

func matchesWatchPrefix(prefix, key string) bool {
	return prefix == "" || prefix == key || strings.HasPrefix(key, prefix+"/")
}
