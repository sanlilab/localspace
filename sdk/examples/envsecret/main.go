// Command envsecret is an example localspace plugin: the secret store "env", which reads ${secret:strapi/app_keys}
// from LOCALSPACE_SECRET_STRAPI_APP_KEYS, the command `lo hello`, and the MCP tool env_secret, which tells a coding
// agent where a secret comes from. Install it as ~/.localspace/plugins/lo-plugin-envsecret and set `secrets: env` in
// config.yaml.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/sdk"
)

const prefix = "LOCALSPACE_SECRET_"

type envSecret struct{}

func variable(path string) string {
	return prefix + strings.ToUpper(strings.NewReplacer("/", "_", "-", "_", ".", "_").Replace(path))
}

func (envSecret) Resolve(_ context.Context, path string) (string, error) {
	v, ok := os.LookupEnv(variable(path))
	if !ok {
		return "", &sdk.Error{
			Code:    sdk.NotFound,
			Message: fmt.Sprintf("secret %s: %s is not set", path, variable(path)),
		}
	}

	return v, nil
}

func (envSecret) Set(context.Context, string, string) error {
	return &sdk.Error{Code: sdk.Invalid, Message: "the env secret store is read-only; export the variable instead"}
}

func (envSecret) List(context.Context) ([]string, error) {
	var paths []string

	for _, kv := range os.Environ() {
		if name, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(name, prefix) {
			paths = append(paths, strings.ToLower(strings.TrimPrefix(name, prefix)))
		}
	}

	slices.Sort(paths)

	return paths, nil
}

// secretSource is what env_secret answers: never the value.
type secretSource struct {
	Variable string `json:"variable"`
	Set      bool   `json:"set"`
}

// envSecretTool tells which environment variable holds a secret and whether it is set.
func envSecretTool(_ context.Context, input json.RawMessage) (any, error) {
	var args struct {
		Path string `json:"path"`
	}

	if err := json.Unmarshal(input, &args); err != nil || args.Path == "" {
		return nil, &sdk.Error{Code: sdk.Invalid, Message: "path is required, such as strapi/app_keys"}
	}

	_, set := os.LookupEnv(variable(args.Path))

	return secretSource{Variable: variable(args.Path), Set: set}, nil
}

func main() {
	sdk.Serve(sdk.Plugin{
		Secrets: map[string]sdk.Secret{"env": envSecret{}},
		Commands: map[string]sdk.Command{
			"hello": {
				Short: "Say hello from the envsecret plugin",
				Run: func(_ context.Context, _ []string, stdout io.Writer) error {
					_, err := fmt.Fprintln(stdout, "hello from envsecret")

					return err
				},
			},
		},
		Tools: map[string]sdk.Tool{
			"env_secret": {
				Description: "Say which environment variable holds a ${secret:path} of the env store and whether " +
					"it is set, never its value.",
				InputSchema: map[string]any{
					"type":       "object",
					"properties": map[string]any{"path": map[string]any{"type": "string"}},
					"required":   []string{"path"},
				},
				Effect: sdk.ToolReads,
				Run:    envSecretTool,
			},
		},
	})
}
