package bbolt

import (
	"bytes"
	"context"
	"errors"

	bolt "go.etcd.io/bbolt"

	"github.com/otelfleet/otelcol-lsp/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/storage/kv"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

type KVBroker struct{ db *DB }

func NewKVBroker(db *DB) *KVBroker                   { return &KVBroker{db: db} }
func (k *KVBroker) KeyValue(prefix string) kv.BaseKV { return &prefixedKV{db: k.db, prefix: prefix} }

type prefixedKV struct {
	db     *DB
	prefix string
}

func (k *prefixedKV) key(key string) []byte { return []byte(k.prefix + "/" + key) }
func (k *prefixedKV) listPrefix(prefix string) []byte {
	if prefix == "" {
		return k.key("")
	}
	return k.key(prefix + "/")
}

func (k *prefixedKV) Put(ctx context.Context, key string, value []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := k.db.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("data")).Put(k.key(key), value); err != nil {
			return err
		}
		return k.appendChange(tx, opModify, key)
	})
	if err == nil {
		k.db.signal.Broadcast(ctx)
	}
	return err
}

func (k *prefixedKV) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := k.db.db.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("data")).Delete(k.key(key)); err != nil {
			return err
		}
		return k.appendChange(tx, opDelete, key)
	})
	if err == nil {
		k.db.signal.Broadcast(ctx)
	}
	return err
}

func (k *prefixedKV) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var value []byte
	err := k.db.db.View(func(tx *bolt.Tx) error {
		data := tx.Bucket([]byte("data")).Get(k.key(key))
		if data == nil {
			return grpcutil.ErrorNotFound(errors.New("key not found"))
		}
		value = make([]byte, len(data))
		copy(value, data)
		return nil
	})
	return value, err
}

func (k *prefixedKV) GetLatest(ctx context.Context, prefix string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	lower := k.listPrefix(prefix)
	upper := bytes.Clone(lower)
	upper[len(upper)-1]++
	var value []byte
	err := k.db.db.View(func(tx *bolt.Tx) error {
		cursor := tx.Bucket([]byte("data")).Cursor()
		key, _ := cursor.Seek(upper)
		var data []byte
		if key == nil {
			key, data = cursor.Last()
		} else {
			key, data = cursor.Prev()
		}
		if !bytes.HasPrefix(key, lower) {
			return grpcutil.ErrorNotFound(errors.New("key not found"))
		}
		value = make([]byte, len(data))
		copy(value, data)
		return nil
	})
	return value, err
}

func (k *prefixedKV) ListKeys(ctx context.Context, prefix string) ([]string, error) {
	lower := k.listPrefix(prefix)
	keys := []string{}
	err := k.db.db.View(func(tx *bolt.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		cursor := tx.Bucket([]byte("data")).Cursor()
		for key, _ := cursor.Seek(lower); bytes.HasPrefix(key, lower); key, _ = cursor.Next() {
			if err := ctx.Err(); err != nil {
				return err
			}
			keys = append(keys, string(key[len(lower):]))
		}
		return nil
	})
	return keys, err
}

func (k *prefixedKV) ListEntries(ctx context.Context, prefix string) ([]kv.Entry, error) {
	lower := k.listPrefix(prefix)
	entries := []kv.Entry{}
	err := k.db.db.View(func(tx *bolt.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		cursor := tx.Bucket([]byte("data")).Cursor()
		for key, data := cursor.Seek(lower); bytes.HasPrefix(key, lower); key, data = cursor.Next() {
			if err := ctx.Err(); err != nil {
				return err
			}
			value := make([]byte, len(data))
			copy(value, data)
			entries = append(entries, kv.Entry{Key: string(key[len(lower):]), Value: value})
		}
		return nil
	})
	return entries, err
}

func (k *prefixedKV) List(ctx context.Context, prefix string) ([][]byte, error) {
	entries, err := k.ListEntries(ctx, prefix)
	if err != nil {
		return nil, err
	}
	values := make([][]byte, len(entries))
	for i, entry := range entries {
		values[i] = entry.Value
	}
	return values, nil
}

func (k *prefixedKV) Watch(ctx context.Context, prefix string) (<-chan kv.WatchEvent, error) {
	wakeup := k.db.signal.Bind()
	cursor, err := k.currentVersion()
	if err != nil {
		k.db.signal.Unbind(wakeup)
		return nil, err
	}
	out := make(chan kv.WatchEvent, 16)
	go func() {
		defer close(out)
		defer k.db.signal.Unbind(wakeup)
		for {
			select {
			case <-ctx.Done():
				return
			case <-k.db.ctx.Done():
				return
			case <-wakeup:
				next, err := k.drainChanges(ctx, out, prefix, cursor)
				if err != nil {
					if ctx.Err() == nil && k.db.ctx.Err() == nil {
						logutil.From(ctx).With("prefix", prefix, "err", err).Error("failed to read changelog")
					}
					return
				}
				cursor = next
			}
		}
	}()
	return out, nil
}

var (
	_ kv.Broker = (*KVBroker)(nil)
	_ kv.BaseKV = (*prefixedKV)(nil)
)
