package s3

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// contentTypeRecord is the tar header record that keeps an object's content type.
	contentTypeRecord = "LOCALSPACE.content-type"
	// inMemory is the largest object a restore holds in memory; a larger one waits in a temporary file, because
	// the SDK signs a body it can read twice.
	inMemory = 8 << 20
	fileMode = 0o600
)

// bucketOf is the bucket the resource keeps its objects in.
func bucketOf(r contract.ResourceSpec, d map[string]string) string {
	if d["bucket"] != "" {
		return d["bucket"]
	}

	return bucket(r)
}

// Snapshot implements [contract.Snapshotter]: the objects of the bucket as a tar archive, named by key, each with
// its content type. The marker object is not part of it.
func (Resource) Snapshot(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, w io.Writer,
) error {
	c, _, err := client(ctx, p.Server)
	if err != nil {
		return err
	}

	name := bucketOf(r, d)
	archive := tar.NewWriter(w)
	pages := awss3.NewListObjectsV2Paginator(c, &awss3.ListObjectsV2Input{Bucket: &name})

	for pages.HasMorePages() {
		page, pageErr := pages.NextPage(ctx)
		if pageErr != nil {
			return fmt.Errorf("list s3 bucket %s: %w", name, pageErr)
		}

		for _, o := range page.Contents {
			if key := aws.ToString(o.Key); key != markerKey {
				if err = copyObject(ctx, c, archive, name, key); err != nil {
					return err
				}
			}
		}
	}

	if err = archive.Close(); err != nil {
		return fmt.Errorf("write the archive of s3 bucket %s: %w", name, err)
	}

	return nil
}

func copyObject(ctx context.Context, c *awss3.Client, archive *tar.Writer, bucket, key string) error {
	obj, err := c.GetObject(ctx, &awss3.GetObjectInput{Bucket: &bucket, Key: &key})
	if err != nil {
		return fmt.Errorf("read s3 object %s: %w", key, err)
	}

	defer func() { _ = obj.Body.Close() }()

	hdr := &tar.Header{
		Typeflag: tar.TypeReg, Name: key, Size: aws.ToInt64(obj.ContentLength), Mode: fileMode,
		PAXRecords: map[string]string{contentTypeRecord: aws.ToString(obj.ContentType)},
	}

	if err = archive.WriteHeader(hdr); err != nil {
		return fmt.Errorf("write s3 object %s: %w", key, err)
	}

	if _, err = io.Copy(archive, obj.Body); err != nil {
		return fmt.Errorf("write s3 object %s: %w", key, err)
	}

	return nil
}

// Restore implements [contract.Snapshotter]: the bucket is emptied, claimed again with its marker and filled with
// the archive's objects.
func (Resource) Restore(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, in io.Reader,
) error {
	c, _, err := client(ctx, p.Server)
	if err != nil {
		return err
	}

	name := bucketOf(r, d)

	st, err := state(ctx, c, name)

	switch {
	case err != nil:
		return err
	case st.owner != "" && st.owner != r.Marker():
		return contract.Errorf(contract.Conflict, "s3 bucket %s belongs to %s, not %s; left untouched",
			name, st.owner, r.Marker())
	}

	if !st.exists {
		if _, err = c.CreateBucket(ctx, &awss3.CreateBucketInput{Bucket: &name}); err != nil {
			return fmt.Errorf("create s3 bucket %s: %w", name, err)
		}
	}

	if err = emptyBucket(ctx, c, name); err != nil {
		return err
	}

	if err = put(ctx, c, name, markerKey, "", bytes.NewReader([]byte(r.Marker()))); err != nil {
		return err
	}

	archive := tar.NewReader(in)

	for {
		hdr, nextErr := archive.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil
		}

		if nextErr != nil {
			return fmt.Errorf("read the snapshot: %w", nextErr)
		}

		if err = restoreObject(ctx, c, name, hdr, archive); err != nil {
			return err
		}
	}
}

func restoreObject(ctx context.Context, c *awss3.Client, bucket string, hdr *tar.Header, body io.Reader) error {
	data, done, err := spool(body, hdr.Size)
	if err != nil {
		return fmt.Errorf("read s3 object %s: %w", hdr.Name, err)
	}

	defer done()

	return put(ctx, c, bucket, hdr.Name, hdr.PAXRecords[contentTypeRecord], data)
}

func put(ctx context.Context, c *awss3.Client, bucket, key, contentType string, body io.ReadSeeker) error {
	in := &awss3.PutObjectInput{Bucket: &bucket, Key: &key, Body: body}
	if contentType != "" {
		in.ContentType = &contentType
	}

	if _, err := c.PutObject(ctx, in); err != nil {
		return fmt.Errorf("write s3 object %s: %w", key, err)
	}

	return nil
}

// spool reads size bytes of body into memory, or into a temporary file when there are many; done frees it.
func spool(body io.Reader, size int64) (io.ReadSeeker, func(), error) {
	if size <= inMemory {
		data, err := io.ReadAll(body)

		return bytes.NewReader(data), func() {}, err
	}

	f, err := os.CreateTemp("", "lo-s3-*")
	if err != nil {
		return nil, func() {}, err
	}

	done := func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}

	if _, err = io.Copy(f, body); err != nil {
		done()

		return nil, func() {}, err
	}

	if _, err = f.Seek(0, io.SeekStart); err != nil {
		done()

		return nil, func() {}, err
	}

	return f, done, nil
}
