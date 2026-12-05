package docker

import (
	"slices"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// The container options of a service reach docker create as compose users expect them: the platform, the working
// directory, each capability, the memory and CPU limits, extra ports on their allocated host ports, a bind and an external volume, and an
// entrypoint whose further words come before the args.
func TestContainerOptionsReachDockerCreate(t *testing.T) {
	t.Parallel()

	u := contract.Unit{
		Owner:      "ws",
		Name:       "worker",
		Platform:   "linux/amd64",
		WorkingDir: "/app",
		CapAdd:     []string{"NET_ADMIN"},
		Ports:      []contract.PortMap{{Host: 20005, Container: 9090}},
		Mounts: []contract.Mount{
			{Source: "/src/conf", Target: "/conf", Bind: true, ReadOnly: true},
			{Source: "cache", Target: "/cache", External: true},
		},
		Entrypoint:  []string{"/bin/tini", "--"},
		Args:        []string{"worker", "--queue", "a"},
		MemoryBytes: 64 << 20,
		CPUs:        0.5,
	}

	flags := strings.Join(runFlags(u, "ls-ws-worker"), " ")

	for _, want := range []string{
		"--platform linux/amd64", "--workdir /app", "--cap-add NET_ADMIN", "-p 127.0.0.1:20005:9090",
		"-v /src/conf:/conf:ro", "-v cache:/cache", "--entrypoint /bin/tini", "--memory 67108864", "--cpus 0.5",
	} {
		if !strings.Contains(flags, want) {
			t.Errorf("flags %q lack %q", flags, want)
		}
	}

	if got, want := command(u), []string{"--", "worker", "--queue", "a"}; !slices.Equal(got, want) {
		t.Errorf("command = %v, want %v", got, want)
	}
}
