package contract

// The Docker names localspace gives what it runs all start with "ls-", which keeps docker compose commands for a
// project of the user's own with the same name off them and marks the objects as localspace's.
const (
	namePrefix = "ls-"
	// ServerOwner owns the shared resource servers localspace runs.
	ServerOwner = "server"
	// ServerNetwork is the network every shared resource server is on, so that workspaces reach it by name.
	ServerNetwork = "localspace-servers"
)

// OwnerName is the name of what an owner has one of: its network, or the project its units are grouped under.
func OwnerName(owner string) string {
	return namePrefix + owner
}

// UnitName is the name of the container, image or volume a unit or resource of an owner gets.
func UnitName(owner, name string) string {
	return OwnerName(owner) + "-" + name
}

// DataVolume is the volume that holds the data of a unit or resource of an owner.
func DataVolume(owner, name string) string {
	return UnitName(owner, name) + "-data"
}

// Marker is what a live database, bucket or similar carries to say that it belongs to r.
func (r ResourceSpec) Marker() string {
	return "localspace:" + r.Owner + ":" + r.Name
}
