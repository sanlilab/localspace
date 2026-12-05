package contract

import (
	"context"
	"io"
	"time"
)

// Snapshotter is a resource kind that can save the data of a resource and put it back. It is optional: a kind that
// is not one is listed as skipped by a snapshot, never left out without a word.
type Snapshotter interface {
	// Snapshot writes the data of r to w in a form Restore reads. p is where r lives, running; d are its details.
	Snapshot(ctx context.Context, r ResourceSpec, p Provision, d map[string]string, w io.Writer) error
	// Restore replaces the data of r with what Snapshot wrote, keeping what marks r as the workspace's.
	Restore(ctx context.Context, r ResourceSpec, p Provision, d map[string]string, in io.Reader) error
}

// VolumeArchiver is an engine that can save the files of a volume as a gzip tar and put them back. It is optional:
// without it, a volume resource cannot be snapshotted.
type VolumeArchiver interface {
	// ArchiveVolume writes the files of volume name of endpoint to w as a gzip tar.
	ArchiveVolume(ctx context.Context, endpoint, name string, w io.Writer) error
	// RestoreVolume removes the files of volume name of endpoint, then extracts the gzip tar in into it.
	RestoreVolume(ctx context.Context, endpoint, name string, in io.Reader) error
}

// Snapshot is a named copy of the data of a workspace's resources, kept on this machine.
type Snapshot struct {
	Workspace string    `json:"workspace"`
	Name      string    `json:"name"`
	Created   time.Time `json:"created"`
	// Size is the bytes the snapshot's files take.
	Size      int64              `json:"size"`
	Resources []SnapshotResource `json:"resources"`
}

// SnapshotResource is one resource of a snapshot.
type SnapshotResource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Version is the server's major version, such as 16; 0 when the template named none.
	Version int `json:"version,omitzero"`
	// Bytes is the size of the saved data.
	Bytes int64 `json:"bytes,omitzero"`
	// Skipped says why nothing was saved or restored, such as a kind that cannot be snapshotted; empty when it was.
	Skipped string `json:"skipped,omitempty"`
}

// SnapshotRequest asks [Core.Snapshot] for a copy of the data of Resources of workspace Workspace.
type SnapshotRequest struct {
	Workspace string `json:"workspace"`
	// Name is the snapshot's name; empty takes the time.
	Name string `json:"name,omitempty"`
	// Resources limits the snapshot to these resources; empty takes every resource of the workspace.
	Resources []string `json:"resources,omitempty"`
}

// RestoreRequest asks [Core.Restore] to put a snapshot's data back.
type RestoreRequest struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	// Resources limits the restore to these resources; empty restores every resource of the snapshot.
	Resources []string `json:"resources,omitempty"`
}
