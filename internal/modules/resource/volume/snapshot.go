package volume

import (
	"context"
	"io"

	"github.com/sanlilab/localspace/internal/contract"
)

func archiver(p contract.Provision) (contract.VolumeArchiver, error) {
	a, ok := p.Engine.(contract.VolumeArchiver)
	if !ok {
		return nil, contract.Errorf(contract.Unavailable, "this engine cannot copy the files of a volume")
	}

	return a, nil
}

// Snapshot implements [contract.Snapshotter]: the files of the volume as a gzip tar, made by the engine.
func (Resource) Snapshot(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, _ map[string]string, w io.Writer,
) error {
	a, err := archiver(p)
	if err != nil {
		return err
	}

	return a.ArchiveVolume(ctx, p.Endpoint, volumeName(r), w)
}

// Restore implements [contract.Snapshotter]: the volume's files are removed and the archive's take their place.
func (Resource) Restore(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, _ map[string]string, in io.Reader,
) error {
	a, err := archiver(p)
	if err != nil {
		return err
	}

	return a.RestoreVolume(ctx, p.Endpoint, volumeName(r), in)
}
