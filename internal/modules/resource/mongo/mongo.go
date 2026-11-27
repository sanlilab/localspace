// Package mongo is the built-in mongo resource: a container per workspace, or a database per workspace
// on a shared server, claimed with a marker document naming the workspace.
package mongo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
	gomongo "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the resource is provided under.
const ServiceName = "resource.mongo"

const (
	defaultPort    = 27017
	defaultVersion = 8
	// markers holds one document naming the workspace that owns the database.
	markers      = "_localspace"
	markerID     = "owner"
	readyTimeout = 60 * time.Second
	readyPoll    = 300 * time.Millisecond
	// selectTimeout bounds one ping, so the wait above polls a server that is still starting.
	selectTimeout = 2 * time.Second
	attrName      = "name"
)

// Module plugs the resource into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the resource.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Resource](r.Injector(), ServiceName, Resource{})

	return nil
}

// Resource implements [contract.Resource] for mongo.
type Resource struct{}

// Isolations implements [contract.Resource].
func (Resource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// DefaultPort implements [contract.Resource].
func (Resource) DefaultPort() int { return defaultPort }

func image(v int) string {
	if v == 0 {
		v = defaultVersion
	}

	return "mongo:" + strconv.Itoa(v)
}

// Instance implements [contract.Resource].
func (Resource) Instance(r contract.ResourceSpec, _ string) (*contract.Unit, error) {
	return &contract.Unit{
		Owner: r.Owner, Name: r.Name, Image: image(r.Version), Port: defaultPort,
		Mounts: []contract.Mount{{Source: "ls-" + r.Owner + "-" + r.Name + "-data", Target: "/data/db"}},
	}, nil
}

// SharedServer implements [contract.Resource].
func (Resource) SharedServer(v int) (*contract.Unit, error) {
	if v == 0 {
		v = defaultVersion
	}

	name := "mongo-" + strconv.Itoa(v)

	return &contract.Unit{
		Owner: "server", Name: name, Image: image(v), Port: defaultPort, Network: "localspace-servers",
		Mounts: []contract.Mount{{Source: "ls-server-" + name + "-data", Target: "/data/db"}},
	}, nil
}

var unsafeName = regexp.MustCompile(`[^a-z0-9_]+`)

func safe(s string) string {
	return strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(s), "_"), "_")
}

// dbName is the resource's database: named after the resource in its own server, after the workspace too on a
// shared one.
func dbName(r contract.ResourceSpec) string {
	if r.Isolation == contract.Database {
		return "ls_" + safe(r.Owner) + "_" + safe(r.Name)
	}

	return safe(r.Name)
}

func marker(r contract.ResourceSpec) string {
	return "localspace:" + r.Owner + ":" + r.Name
}

func serverURI(s contract.Server) string {
	if s.URL != "" {
		return s.URL
	}

	return "mongodb://" + net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// client connects to the server, waiting until it answers.
func client(ctx context.Context, s contract.Server) (*gomongo.Client, error) {
	c, err := gomongo.Connect(options.Client().ApplyURI(serverURI(s)).SetServerSelectionTimeout(selectTimeout))
	if err != nil {
		return nil, contract.Errorf(contract.Invalid, "mongo server %s: %w", serverURI(s), err)
	}

	deadline := time.Now().Add(readyTimeout)

	for {
		err = c.Ping(ctx, nil)
		if err == nil {
			return c, nil
		}

		if time.Now().After(deadline) {
			_ = c.Disconnect(context.WithoutCancel(ctx))

			return nil, contract.Errorf(contract.Unavailable, "mongo did not answer within %s: %w", readyTimeout, err)
		}

		select {
		case <-ctx.Done():
			_ = c.Disconnect(context.WithoutCancel(ctx))

			return nil, fmt.Errorf("wait for mongo: %w", ctx.Err())
		case <-time.After(readyPoll):
		}
	}
}

// owner reads the database's marker; "" when it has none.
func owner(ctx context.Context, db *gomongo.Database) (string, error) {
	var doc struct {
		Value string `bson:"value"`
	}

	err := db.Collection(markers).FindOne(ctx, bson.D{{Key: "_id", Value: markerID}}).Decode(&doc)

	switch {
	case errors.Is(err, gomongo.ErrNoDocuments):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("read the owner of mongo database %s: %w", db.Name(), err)
	}

	return doc.Value, nil
}

// empty reports whether the database holds no collection besides the marker's.
func empty(ctx context.Context, db *gomongo.Database) (bool, error) {
	names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: bson.D{{Key: "$ne", Value: markers}}}})
	if err != nil {
		return false, fmt.Errorf("list collections of mongo database %s: %w", db.Name(), err)
	}

	return len(names) == 0, nil
}

// Provide implements [contract.Resource]: the database is claimed with a marker document; one that already names
// the workspace is kept, one that names nobody but holds data, or names someone else, is refused.
func (Resource) Provide(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	c, err := client(ctx, p.Server)
	if err != nil {
		return nil, err
	}

	defer func() { _ = c.Disconnect(context.WithoutCancel(ctx)) }()

	db := c.Database(dbName(r))
	d := map[string]string{"db": db.Name(), "marker": marker(r)}

	current, err := owner(ctx, db)
	if err != nil {
		return nil, err
	}

	switch {
	case current == marker(r):
		return d, nil
	case current != "":
		return nil, contract.Errorf(contract.Conflict, "mongo database %s belongs to %s, not %s", db.Name(), current,
			marker(r))
	}

	isEmpty, err := empty(ctx, db)
	if err != nil {
		return nil, err
	}

	if !isEmpty {
		return nil, contract.Errorf(contract.Conflict,
			"mongo database %s already holds data that localspace did not create; left untouched", db.Name())
	}

	if _, err = db.Collection(markers).InsertOne(ctx, bson.D{
		{Key: "_id", Value: markerID}, {Key: "value", Value: marker(r)},
	}); err != nil {
		return nil, fmt.Errorf("mark mongo database %s: %w", db.Name(), err)
	}

	return d, nil
}

// Attributes implements [contract.Resource].
func (Resource) Attributes() []string { return []string{"url", "host", "port", attrName} }

// References implements [contract.Resource].
func (Resource) References(r contract.ResourceSpec, d map[string]string, a contract.Address) map[string]string {
	name := d["db"]
	if name == "" {
		name = dbName(r)
	}

	host := net.JoinHostPort(a.Host, strconv.Itoa(a.Port))
	u := url.URL{Scheme: "mongodb", Host: host, Path: "/" + name}

	return map[string]string{"url": u.String(), "host": a.Host, "port": strconv.Itoa(a.Port), attrName: name}
}

// Drop implements [contract.Resource]: a database on a shared server is dropped only while its marker names the
// workspace. One without a marker that holds nothing is already gone; one that holds someone else's data is left
// alone. An instance goes with its container and volume.
func (Resource) Drop(ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string) error {
	if r.Isolation != contract.Database || d["db"] == "" {
		return nil
	}

	c, err := client(ctx, p.Server)
	if err != nil {
		return err
	}

	defer func() { _ = c.Disconnect(context.WithoutCancel(ctx)) }()

	db := c.Database(d["db"])

	current, err := owner(ctx, db)
	if err != nil {
		return err
	}

	if current != marker(r) {
		if isEmpty, emptyErr := empty(ctx, db); emptyErr == nil && isEmpty {
			return nil
		}

		return contract.Errorf(contract.Conflict, "mongo database %s is no longer %s's (owner %q); left untouched",
			db.Name(), marker(r), current)
	}

	if err = db.Drop(ctx); err != nil {
		return fmt.Errorf("drop mongo database %s: %w", db.Name(), err)
	}

	return nil
}
