// Package s3 is the built-in s3 resource: S3-compatible object storage from SeaweedFS, a container per
// workspace, or a bucket per workspace on a shared server, claimed with a marker object naming the workspace.
package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the resource is provided under.
const ServiceName = "resource.s3"

const (
	defaultPort = 8333
	// image runs `weed mini`: master, volume, filer and the S3 gateway in one process.
	image = "chrislusf/seaweedfs:4.55"
	// The credentials localspace's own servers start with; they guard nothing beyond this machine.
	accessKey = "localspace"
	secretKey = "localspace-secret" //nolint:gosec // G101: a local server's fixed key, like postgres's trust login.
	region    = "us-east-1"
	// markerKey is the object naming the workspace that owns the bucket.
	markerKey    = ".localspace-owner"
	minBucketLen = 3
	// probeKeys lists enough of a bucket to tell the marker alone from anything more.
	probeKeys    = 2
	readyTimeout = 60 * time.Second
	readyPoll    = 300 * time.Millisecond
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

// Resource implements [contract.Resource] for s3.
type Resource struct{}

// Isolations implements [contract.Resource].
func (Resource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// DefaultPort implements [contract.Resource].
func (Resource) DefaultPort() int { return defaultPort }

func server(owner, name, network, volume string) *contract.Unit {
	return &contract.Unit{
		Owner: owner, Name: name, Image: image, Port: defaultPort, Network: network,
		Env:    map[string]string{"AWS_ACCESS_KEY_ID": accessKey, "AWS_SECRET_ACCESS_KEY": secretKey},
		Mounts: []contract.Mount{{Source: volume, Target: "/data"}},
	}
}

// Instance implements [contract.Resource].
func (Resource) Instance(r contract.ResourceSpec, _ string) (*contract.Unit, error) {
	return server(r.Owner, r.Name, "", "ls-"+r.Owner+"-"+r.Name+"-data"), nil
}

// SharedServer implements [contract.Resource]. The version picks nothing: one SeaweedFS serves every workspace.
func (Resource) SharedServer(int) (*contract.Unit, error) {
	return server("server", "s3", "localspace-servers", "ls-server-s3-data"), nil
}

var unsafeName = regexp.MustCompile(`[^a-z0-9-]+`)

// bucket is the resource's bucket: named after the resource in its own server, after the workspace too on a
// shared one. Bucket names are 3-63 lowercase letters, digits and hyphens.
func bucket(r contract.ResourceSpec) string {
	name := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(r.Name), "-"), "-")
	if r.Isolation == contract.Database || len(name) < minBucketLen {
		name = "ls-" + strings.ToLower(r.Owner) + "-" + name
	}

	return name
}

func marker(r contract.ResourceSpec) string {
	return "localspace:" + r.Owner + ":" + r.Name
}

// conn is a server's address and the credentials it takes.
type conn struct{ base, key, secret string }

// endpoint is the server's address and credentials: those of a server: URL (http://key:secret@host:port), else
// the ones localspace's own servers start with.
func endpoint(s contract.Server) (conn, error) {
	if s.URL == "" {
		return conn{
				base:   "http://" + net.JoinHostPort(s.Host, strconv.Itoa(s.Port)),
				key:    accessKey,
				secret: secretKey,
			},
			nil
	}

	u, err := url.Parse(s.URL)
	if err != nil {
		return conn{}, contract.Errorf(contract.Invalid, "s3 server %s: %w", s.URL, err)
	}

	cn := conn{key: accessKey, secret: secretKey}
	if u.User != nil {
		cn.key = u.User.Username()
		cn.secret, _ = u.User.Password()
	}

	u.User = nil
	cn.base = strings.TrimSuffix(u.String(), "/")

	return cn, nil
}

// client connects to the server, waiting until it answers signed requests.
func client(ctx context.Context, s contract.Server) (*awss3.Client, map[string]string, error) {
	cn, err := endpoint(s)
	if err != nil {
		return nil, nil, err
	}

	c := awss3.New(awss3.Options{
		BaseEndpoint: aws.String(cn.base),
		Region:       region,
		Credentials:  credentials.NewStaticCredentialsProvider(cn.key, cn.secret, ""),
		UsePathStyle: true,
	})
	deadline := time.Now().Add(readyTimeout)

	for {
		_, err = c.ListBuckets(ctx, &awss3.ListBucketsInput{})
		if err == nil {
			return c, map[string]string{"endpoint": cn.base, "accessKey": cn.key, "secretKey": cn.secret}, nil
		}

		if time.Now().After(deadline) {
			return nil, nil, contract.Errorf(contract.Unavailable, "s3 did not answer within %s: %w", readyTimeout, err)
		}

		select {
		case <-ctx.Done():
			return nil, nil, fmt.Errorf("wait for s3: %w", ctx.Err())
		case <-time.After(readyPoll):
		}
	}
}

// bucketState is whether a bucket exists, the workspace its marker names ("" for none) and whether it holds
// nothing besides the marker.
type bucketState struct {
	exists bool
	owner  string
	empty  bool
}

func state(ctx context.Context, c *awss3.Client, name string) (bucketState, error) {
	if _, err := c.HeadBucket(ctx, &awss3.HeadBucketInput{Bucket: &name}); err != nil {
		if _, missing := errors.AsType[*types.NotFound](err); missing {
			return bucketState{empty: true}, nil
		}

		return bucketState{}, fmt.Errorf("read s3 bucket %s: %w", name, err)
	}

	st := bucketState{exists: true}
	obj, err := c.GetObject(ctx, &awss3.GetObjectInput{Bucket: &name, Key: aws.String(markerKey)})

	switch _, noKey := errors.AsType[*types.NoSuchKey](err); {
	case noKey:
	case err != nil:
		return st, fmt.Errorf("read the owner of s3 bucket %s: %w", name, err)
	default:
		body, readErr := io.ReadAll(obj.Body)
		_ = obj.Body.Close()

		if readErr != nil {
			return st, fmt.Errorf("read the owner of s3 bucket %s: %w", name, readErr)
		}

		st.owner = string(body)
	}

	list, err := c.ListObjectsV2(ctx, &awss3.ListObjectsV2Input{Bucket: &name, MaxKeys: aws.Int32(probeKeys)})
	if err != nil {
		return st, fmt.Errorf("list s3 bucket %s: %w", name, err)
	}

	st.empty = !slices.ContainsFunc(
		list.Contents,
		func(o types.Object) bool { return aws.ToString(o.Key) != markerKey },
	)

	return st, nil
}

// Provide implements [contract.Resource]: the bucket is created and claimed with a marker object; one that already
// names the workspace is kept, one that names nobody but holds data, or names someone else, is refused.
func (Resource) Provide(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	c, d, err := client(ctx, p.Server)
	if err != nil {
		return nil, err
	}

	name := bucket(r)
	d["bucket"], d["marker"] = name, marker(r)

	st, err := state(ctx, c, name)

	switch {
	case err != nil:
		return nil, err
	case st.owner == marker(r):
		return d, nil
	case st.owner != "":
		return nil, contract.Errorf(contract.Conflict, "s3 bucket %s belongs to %s, not %s", name, st.owner, marker(r))
	case !st.empty:
		return nil, contract.Errorf(contract.Conflict,
			"s3 bucket %s already holds objects that localspace did not create; left untouched", name)
	}

	if !st.exists {
		if _, err = c.CreateBucket(ctx, &awss3.CreateBucketInput{Bucket: &name}); err != nil {
			return nil, fmt.Errorf("create s3 bucket %s: %w", name, err)
		}
	}

	if _, err = c.PutObject(ctx, &awss3.PutObjectInput{
		Bucket: &name, Key: aws.String(markerKey), Body: strings.NewReader(marker(r)),
	}); err != nil {
		return nil, fmt.Errorf("mark s3 bucket %s: %w", name, err)
	}

	return d, nil
}

// Attributes implements [contract.Resource].
func (Resource) Attributes() []string {
	return []string{"url", "host", "port", "bucket", "region", "access_key", "secret_key"}
}

// References implements [contract.Resource]. The endpoint's scheme and the credentials come from Provide; the
// address is the consumer's.
func (Resource) References(r contract.ResourceSpec, d map[string]string, a contract.Address) map[string]string {
	scheme := "http"
	if u, err := url.Parse(d["endpoint"]); err == nil && u.Scheme != "" {
		scheme = u.Scheme
	}

	name := d["bucket"]
	if name == "" {
		name = bucket(r)
	}

	return map[string]string{
		"url":        scheme + "://" + net.JoinHostPort(a.Host, strconv.Itoa(a.Port)),
		"host":       a.Host,
		"port":       strconv.Itoa(a.Port),
		"bucket":     name,
		"region":     region,
		"access_key": d["accessKey"],
		"secret_key": d["secretKey"],
	}
}

// Drop implements [contract.Resource]: a bucket on a shared server is emptied and removed only while its marker
// names the workspace. One that is gone, or has no marker and holds nothing, needs nothing; one that holds someone
// else's objects is left alone. An instance goes with its container and volume.
func (Resource) Drop(ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string) error {
	if r.Isolation != contract.Database || d["bucket"] == "" {
		return nil
	}

	c, _, err := client(ctx, p.Server)
	if err != nil {
		return err
	}

	name := d["bucket"]

	st, err := state(ctx, c, name)

	switch {
	case err != nil:
		return err
	case !st.exists, st.owner == "" && st.empty:
		return nil
	case st.owner != marker(r):
		return contract.Errorf(contract.Conflict, "s3 bucket %s is no longer %s's (owner %q); left untouched",
			name, marker(r), st.owner)
	}

	if err = emptyBucket(ctx, c, name); err != nil {
		return err
	}

	if _, err = c.DeleteBucket(ctx, &awss3.DeleteBucketInput{Bucket: &name}); err != nil {
		return fmt.Errorf("remove s3 bucket %s: %w", name, err)
	}

	return nil
}

func emptyBucket(ctx context.Context, c *awss3.Client, name string) error {
	pages := awss3.NewListObjectsV2Paginator(c, &awss3.ListObjectsV2Input{Bucket: &name})

	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("list s3 bucket %s: %w", name, err)
		}

		if len(page.Contents) == 0 {
			continue
		}

		ids := make([]types.ObjectIdentifier, 0, len(page.Contents))
		for _, o := range page.Contents {
			ids = append(ids, types.ObjectIdentifier{Key: o.Key})
		}

		if _, err = c.DeleteObjects(ctx, &awss3.DeleteObjectsInput{
			Bucket: &name, Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)},
		}); err != nil {
			return fmt.Errorf("empty s3 bucket %s: %w", name, err)
		}
	}

	return nil
}
