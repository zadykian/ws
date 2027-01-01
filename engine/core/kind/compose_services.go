package kind

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
)

// composeFile is the file of a project's directory that compose reads, of the names it looks for.
const composeFile = "compose.yaml"

// keptService is a service that a project's compose.yaml keeps running, with its containers that run
// now.
type keptService struct {
	name       string
	containers []runningContainer
}

// runningContainer is a container that runs, as a line of docker compose ps gives it. Its Health is
// empty where its image and its service give no check.
type runningContainer struct {
	Service string `json:"Service"`
	Health  string `json:"Health"`
	ID      string `json:"ID"`
}

// kept reads the services that the project keeps running, sorted, each with its containers that run.
func (p composeProject) kept(ctx context.Context) ([]keptService, error) {
	compose, err := p.m.ReadRootFile(path.Join(p.dir, composeFile))
	if err != nil {
		return nil, err
	}
	names, err := keepRunning(ctx, p.project, compose)
	if err != nil {
		return nil, err
	}
	out, err := p.m.RunRoot(ctx, "docker", "compose", "--project-name", p.project, "ps", "--status", "running", "--format", "json")
	if err != nil {
		return nil, err
	}
	running, err := containersOf(out)
	if err != nil {
		return nil, fmt.Errorf("docker compose ps of %s: %w", p.project, err)
	}
	kept := make([]keptService, 0, len(names))
	for _, name := range names {
		kept = append(kept, keptService{name, running[name]})
	}
	return kept, nil
}

// containersOf reads the output of docker compose ps, a JSON object a container, by service.
func containersOf(out []byte) (map[string][]runningContainer, error) {
	running := map[string][]runningContainer{}
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var c runningContainer
		if err := d.Decode(&c); errors.Is(err, io.EOF) {
			return running, nil
		} else if err != nil {
			return nil, err
		}
		running[c.Service] = append(running[c.Service], c)
	}
}

// keepRunning returns the services of a project's compose.yaml whose restart policy is always or
// unless-stopped, sorted. It reads the file as compose's model, which resolves the anchors and the
// short forms. It resolves no environment, as a file that an env_file names may not exist yet, and
// fills no variable, as each would be blank and warn.
func keepRunning(ctx context.Context, project string, compose []byte) ([]string, error) {
	p, err := loader.LoadWithContext(ctx, types.ConfigDetails{
		WorkingDir:  "/",
		ConfigFiles: []types.ConfigFile{{Filename: composeFile, Content: compose}},
		Environment: types.Mapping{},
	}, func(o *loader.Options) {
		o.SkipResolveEnvironment = true
		o.SkipInterpolation = true
		o.SetProjectName(project, true)
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", composeFile, err)
	}
	var names []string
	for name, s := range p.Services {
		if s.Restart == types.RestartPolicyAlways || s.Restart == types.RestartPolicyUnlessStopped {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}
