package docker

import (
	"bytes"
	"context"
	"io"
)

// archiveImage is the image whose tar copies a volume's files: small, and it holds sh, find and gzip.
const archiveImage = "alpine:3"

// ArchiveVolume implements [contract.VolumeArchiver]: a throwaway container with no network mounts the volume
// read-only and streams its files as a gzip tar.
func (Engine) ArchiveVolume(ctx context.Context, endpoint, name string, w io.Writer) error {
	return runArchive(ctx, endpoint, nil, w, name+":/data:ro", "tar", "-czf", "-", "-C", "/data", ".")
}

// RestoreVolume implements [contract.VolumeArchiver].
func (Engine) RestoreVolume(ctx context.Context, endpoint, name string, in io.Reader) error {
	return runArchive(ctx, endpoint, in, io.Discard, name+":/data", "sh", "-c",
		"find /data -mindepth 1 -delete && tar -xzf - -C /data")
}

func runArchive(
	ctx context.Context,
	endpoint string,
	in io.Reader,
	out io.Writer,
	mount string,
	argv ...string,
) error {
	args := append(
		[]string{"run", "--rm", "-i", "--network", "none", "-v", mount, "--entrypoint", "", archiveImage},
		argv...)

	var stderr bytes.Buffer

	cmd := dockerCmd(ctx, endpoint, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &stderr

	if err := cmd.Run(); err != nil {
		return cliError(args, stderr.String(), err)
	}

	return nil
}
