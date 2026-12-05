package mongo

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	gomongo "go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// batchDocs and batchBytes bound one insert: whichever a batch reaches first sends it.
	batchDocs  = 1000
	batchBytes = 16 << 20
	// maxRecord is the largest record a snapshot may hold: a document of 16 MiB and what wraps it.
	maxRecord  = 17 << 20
	lengthSize = 4
	viewType   = "view"
	idIndex    = "_id_"
)

// record is one document of a snapshot, a BSON document itself, so the file is documents one after another. It
// carries a collection's creation options (Options), one of its documents (Doc) or one of its indexes (Index).
type record struct {
	Coll    string   `bson:"c"`
	Options bson.Raw `bson:"o,omitempty"`
	Doc     bson.Raw `bson:"d,omitempty"`
	Index   bson.Raw `bson:"i,omitempty"`
}

// dbOf is the database the resource keeps its collections in.
func dbOf(r contract.ResourceSpec, d map[string]string) string {
	if d["db"] != "" {
		return d["db"]
	}

	return dbName(r)
}

// userCollections lists the collections of db that hold the workspace's data: not the marker's, not the server's.
func userCollections(ctx context.Context, db *gomongo.Database) ([]gomongo.CollectionSpecification, error) {
	specs, err := db.ListCollectionSpecifications(ctx, bson.D{})
	if err != nil {
		return nil, fmt.Errorf("list collections of mongo database %s: %w", db.Name(), err)
	}

	specs = slices.DeleteFunc(specs, func(s gomongo.CollectionSpecification) bool {
		return s.Name == markers || strings.HasPrefix(s.Name, "system.")
	})

	// A view reads the collections it is made from, so it is made after them.
	slices.SortStableFunc(specs, func(a, b gomongo.CollectionSpecification) int {
		return boolOrder(a.Type == viewType) - boolOrder(b.Type == viewType)
	})

	return specs, nil
}

func boolOrder(b bool) int {
	if b {
		return 1
	}

	return 0
}

// inDatabase runs fn on the resource's database, connected for the call only.
func inDatabase(
	ctx context.Context,
	r contract.ResourceSpec,
	p contract.Provision,
	d map[string]string,
	fn func(*gomongo.Database) error,
) error {
	c, err := client(ctx, p.Server)
	if err != nil {
		return err
	}

	defer func() { _ = c.Disconnect(context.WithoutCancel(ctx)) }()

	return fn(c.Database(dbOf(r, d)))
}

// Snapshot implements [contract.Snapshotter]: each collection of the database with its options, documents and
// indexes, through the driver, so it needs no tool in the container.
func (Resource) Snapshot(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, w io.Writer,
) error {
	return inDatabase(ctx, r, p, d, func(db *gomongo.Database) error {
		specs, err := userCollections(ctx, db)
		if err != nil {
			return err
		}

		for _, spec := range specs {
			if err = writeRecord(w, record{Coll: spec.Name, Options: spec.Options}); err != nil {
				return err
			}

			if spec.Type == viewType {
				continue
			}

			if err = dumpDocuments(ctx, db.Collection(spec.Name), w); err != nil {
				return err
			}

			if err = dumpIndexes(ctx, db.Collection(spec.Name), w); err != nil {
				return err
			}
		}

		return nil
	})
}

func writeRecord(w io.Writer, rec record) error {
	data, err := bson.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode a record of %s: %w", rec.Coll, err)
	}

	if _, err = w.Write(data); err != nil {
		return fmt.Errorf("write a record of %s: %w", rec.Coll, err)
	}

	return nil
}

func dumpDocuments(ctx context.Context, coll *gomongo.Collection, w io.Writer) error {
	cur, err := coll.Find(ctx, bson.D{})
	if err != nil {
		return fmt.Errorf("read mongo collection %s: %w", coll.Name(), err)
	}

	defer func() { _ = cur.Close(context.WithoutCancel(ctx)) }()

	for cur.Next(ctx) {
		if err = writeRecord(w, record{Coll: coll.Name(), Doc: cur.Current}); err != nil {
			return err
		}
	}

	if err = cur.Err(); err != nil {
		return fmt.Errorf("read mongo collection %s: %w", coll.Name(), err)
	}

	return nil
}

func dumpIndexes(ctx context.Context, coll *gomongo.Collection, w io.Writer) error {
	cur, err := coll.Indexes().List(ctx)
	if err != nil {
		return fmt.Errorf("list the indexes of mongo collection %s: %w", coll.Name(), err)
	}

	defer func() { _ = cur.Close(context.WithoutCancel(ctx)) }()

	for cur.Next(ctx) {
		if cur.Current.Lookup("name").StringValue() == idIndex {
			continue
		}

		if err = writeRecord(w, record{Coll: coll.Name(), Index: cur.Current}); err != nil {
			return err
		}
	}

	if err = cur.Err(); err != nil {
		return fmt.Errorf("list the indexes of mongo collection %s: %w", coll.Name(), err)
	}

	return nil
}

// Restore implements [contract.Snapshotter]: the collections of the database are dropped, except the marker's, and
// made again from the records.
func (Resource) Restore(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, in io.Reader,
) error {
	return inDatabase(ctx, r, p, d, func(db *gomongo.Database) error {
		current, err := owner(ctx, db)
		if err != nil {
			return err
		}

		if current != "" && current != r.Marker() {
			return contract.Errorf(contract.Conflict, "mongo database %s belongs to %s, not %s; left untouched",
				db.Name(), current, r.Marker())
		}

		if err = dropCollections(ctx, db); err != nil {
			return err
		}

		ins := inserter{db: db}

		for {
			rec, readErr := readRecord(in)
			if errors.Is(readErr, io.EOF) {
				return ins.flush(ctx)
			}

			if readErr != nil {
				return readErr
			}

			if err = ins.apply(ctx, rec); err != nil {
				return err
			}
		}
	})
}

func dropCollections(ctx context.Context, db *gomongo.Database) error {
	specs, err := userCollections(ctx, db)
	if err != nil {
		return err
	}

	// Views first: dropping what a view reads is allowed, but the view would be left pointing at nothing.
	for _, spec := range slices.Backward(specs) {
		if err = db.Collection(spec.Name).Drop(ctx); err != nil {
			return fmt.Errorf("drop mongo collection %s: %w", spec.Name, err)
		}
	}

	return nil
}

// readRecord reads the next BSON document of in, [io.EOF] at the end.
func readRecord(in io.Reader) (record, error) {
	var head [lengthSize]byte

	if _, err := io.ReadFull(in, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return record{}, io.EOF
		}

		return record{}, fmt.Errorf("read the snapshot: %w", err)
	}

	size := int64(binary.LittleEndian.Uint32(head[:]))
	if size < lengthSize+1 || size > maxRecord {
		return record{}, fmt.Errorf("read the snapshot: a record claims %d bytes", size)
	}

	data := make([]byte, size)
	copy(data, head[:])

	if _, err := io.ReadFull(in, data[lengthSize:]); err != nil {
		return record{}, fmt.Errorf("read the snapshot: %w", err)
	}

	var rec record
	if err := bson.Unmarshal(data, &rec); err != nil {
		return record{}, fmt.Errorf("read the snapshot: %w", err)
	}

	return rec, nil
}

// inserter applies records to a database, sending documents in batches.
type inserter struct {
	db    *gomongo.Database
	coll  string
	docs  []any
	bytes int
}

func (i *inserter) apply(ctx context.Context, rec record) error {
	if rec.Coll != i.coll || rec.Doc == nil {
		if err := i.flush(ctx); err != nil {
			return err
		}

		i.coll = rec.Coll
	}

	switch {
	case rec.Doc != nil:
		i.docs, i.bytes = append(i.docs, rec.Doc), i.bytes+len(rec.Doc)
		if len(i.docs) >= batchDocs || i.bytes >= batchBytes {
			return i.flush(ctx)
		}
	case rec.Index != nil:
		spec := without(rec.Index, "ns")

		return i.run(ctx, bson.D{{Key: "createIndexes", Value: rec.Coll}, {Key: "indexes", Value: bson.A{spec}}})
	case rec.Options != nil:
		return i.run(ctx, append(bson.D{{Key: "create", Value: rec.Coll}}, without(rec.Options)...))
	}

	return nil
}

func (i *inserter) flush(ctx context.Context) error {
	if len(i.docs) == 0 {
		return nil
	}

	_, err := i.db.Collection(i.coll).InsertMany(ctx, i.docs)
	i.docs, i.bytes = i.docs[:0], 0

	if err != nil {
		return fmt.Errorf("restore mongo collection %s: %w", i.coll, err)
	}

	return nil
}

func (i *inserter) run(ctx context.Context, cmd bson.D) error {
	if err := i.db.RunCommand(ctx, cmd).Err(); err != nil {
		return fmt.Errorf("restore mongo collection %s: %w", i.coll, err)
	}

	return nil
}

// without is the fields of doc, except the ones named.
func without(doc bson.Raw, names ...string) bson.D {
	elems, _ := doc.Elements()
	out := make(bson.D, 0, len(elems))

	for _, e := range elems {
		if !slices.Contains(names, e.Key()) {
			out = append(out, bson.E{Key: e.Key(), Value: e.Value()})
		}
	}

	return out
}
