package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/sanlilab/localspace/internal/contract"
)

// batch is how many keys one round trip to the server carries.
const batch = 500

// entry is one key of a snapshot: the key, how many milliseconds it has left (0 for no expiry) and its value in
// the form redis DUMP gives, the one RESTORE reads.
type entry struct {
	Key   []byte `json:"k"`
	TTL   int64  `json:"ttl,omitzero"`
	Value []byte `json:"v"`
}

// dbOf is the logical database the resource keeps its keys in.
func dbOf(d map[string]string) (int, error) {
	if d["db"] == "" {
		return 0, nil
	}

	db, err := strconv.Atoi(d["db"])
	if err != nil {
		return 0, fmt.Errorf("redis DB %q: %w", d["db"], err)
	}

	return db, nil
}

// inDatabase runs fn on a client of the resource's logical database, connected for the call only.
func inDatabase(
	ctx context.Context,
	p contract.Provision,
	d map[string]string,
	fn func(c *goredis.Client, db int) error,
) error {
	db, err := dbOf(d)
	if err != nil {
		return err
	}

	c, err := client(ctx, p.Server, db)
	if err != nil {
		return err
	}

	defer func() { _ = c.Close() }()

	return fn(c, db)
}

// Snapshot implements [contract.Snapshotter]: every key of the resource's database as a line of JSON. It reads the
// keys with SCAN, DUMP and PTTL instead of the server's RDB file, which holds every database of a shared server.
func (Resource) Snapshot(
	ctx context.Context, _ contract.ResourceSpec, p contract.Provision, d map[string]string, w io.Writer,
) error {
	return inDatabase(ctx, p, d, func(c *goredis.Client, db int) error {
		enc := json.NewEncoder(w)

		// SCAN may return a key twice; RESTORE REPLACE makes the second one harmless.
		var cursor uint64

		for {
			keys, next, err := c.Scan(ctx, cursor, "*", batch).Result()
			if err != nil {
				return fmt.Errorf("list the keys of redis DB %d: %w", db, err)
			}

			if err = dumpKeys(ctx, c, keys, enc); err != nil {
				return err
			}

			if cursor = next; cursor == 0 {
				return nil
			}
		}
	})
}

// dumpKeys writes the entries of keys; a key that expired since the scan is left out.
func dumpKeys(ctx context.Context, c *goredis.Client, keys []string, enc *json.Encoder) error {
	pipe := c.Pipeline()
	dumps := make([]*goredis.StringCmd, len(keys))
	ttls := make([]*goredis.DurationCmd, len(keys))

	for i, key := range keys {
		dumps[i], ttls[i] = pipe.Dump(ctx, key), pipe.PTTL(ctx, key)
	}

	// Exec returns the first failed command's error; each is read below, where a missing key is no failure.
	_, _ = pipe.Exec(ctx)

	for i, key := range keys {
		value, err := dumps[i].Result()
		if errors.Is(err, goredis.Nil) {
			continue
		}

		if err != nil {
			return fmt.Errorf("dump redis key %q: %w", key, err)
		}

		ttl, err := ttls[i].Result()
		if err != nil {
			return fmt.Errorf("read the expiry of redis key %q: %w", key, err)
		}

		e := entry{Key: []byte(key), Value: []byte(value)}
		if ttl > 0 {
			e.TTL = max(ttl.Milliseconds(), 1)
		}

		if err = enc.Encode(e); err != nil {
			return fmt.Errorf("write redis key %q: %w", key, err)
		}
	}

	return nil
}

// Restore implements [contract.Snapshotter]: the database is emptied, then every key comes back with what time it
// had left.
func (Resource) Restore(
	ctx context.Context, _ contract.ResourceSpec, p contract.Provision, d map[string]string, in io.Reader,
) error {
	return inDatabase(ctx, p, d, func(c *goredis.Client, db int) error {
		if err := c.FlushDB(ctx).Err(); err != nil {
			return fmt.Errorf("flush redis DB %d: %w", db, err)
		}

		dec := json.NewDecoder(in)
		pending := make([]entry, 0, batch)

		for {
			var e entry
			if err := dec.Decode(&e); errors.Is(err, io.EOF) {
				return restoreKeys(ctx, c, pending)
			} else if err != nil {
				return fmt.Errorf("read the snapshot: %w", err)
			}

			if pending = append(pending, e); len(pending) == batch {
				if err := restoreKeys(ctx, c, pending); err != nil {
					return err
				}

				pending = pending[:0]
			}
		}
	})
}

func restoreKeys(ctx context.Context, c *goredis.Client, entries []entry) error {
	if len(entries) == 0 {
		return nil
	}

	pipe := c.Pipeline()

	for _, e := range entries {
		pipe.RestoreReplace(ctx, string(e.Key), time.Duration(e.TTL)*time.Millisecond, string(e.Value))
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("restore redis keys: %w", err)
	}

	return nil
}
