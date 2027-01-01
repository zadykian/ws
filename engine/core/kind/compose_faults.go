package kind

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// restartWindow is how long a container that Docker restarted counts as one that restarts. A loop
// whose runs last some seconds reads as running at every look.
const restartWindow = 5 * time.Minute

// restartFacts prints a container's service, by compose's label, how often Docker restarted it since
// its last start by hand or at a boot, and when its run began.
const restartFacts = `{{index .Config.Labels "com.docker.compose.service"}} {{.RestartCount}} {{.State.StartedAt}}`

// runningProject is the project of a compose unit, with the when that decides whether the machine
// runs it.
type runningProject struct {
	project composeProject
	when    when
	env     Env
}

// ComposeFaults returns a line for each service at fault at now, of those that the compose units
// keep running, with its project and its fault. A project whose when is off on the machine is left
// out. An error comes with the lines of what was read before it.
func ComposeFaults(ctx context.Context, units []Unit, now time.Time) ([]string, error) {
	var faults []string
	for _, u := range units {
		r := u.compose
		if r == nil {
			continue
		}
		why, err := r.when.off(ctx, r.env)
		if err != nil {
			return faults, fmt.Errorf("%s: %w", u.Name, err)
		}
		if why != "" {
			continue
		}
		found, err := r.project.faults(ctx, now)
		faults = append(faults, found...)
		if err != nil {
			return faults, fmt.Errorf("%s: %w", u.Name, err)
		}
	}
	return faults, nil
}

// faults returns a line for each service at fault of those that the project keeps running. A health
// of starting alone is no fault. Where the read of the restarts fails, its error comes with the
// stopped and the unhealthy services.
func (p composeProject) faults(ctx context.Context, now time.Time) ([]string, error) {
	kept, err := p.kept(ctx)
	if err != nil {
		return nil, err
	}
	restarted, err := p.restarted(ctx, kept, now)
	var faults []string
	for _, s := range kept {
		switch {
		case len(s.containers) == 0:
			faults = append(faults, p.project+": "+s.name+" is not running")
		case slices.ContainsFunc(s.containers, func(c runningContainer) bool { return c.Health == "unhealthy" }):
			faults = append(faults, p.project+": "+s.name+" is unhealthy")
		case slices.Contains(restarted, s.name):
			faults = append(faults, p.project+": "+s.name+" restarts")
		}
	}
	return faults, err
}

// restarted returns the services of kept with a container that Docker restarted less than
// restartWindow before now.
func (p composeProject) restarted(ctx context.Context, kept []keptService, now time.Time) ([]string, error) {
	args := []string{"container", "inspect", "--format", restartFacts}
	facts := len(args)
	for _, s := range kept {
		for _, c := range s.containers {
			args = append(args, c.ID)
		}
	}
	if len(args) == facts {
		return nil, nil
	}
	out, err := p.m.RunRoot(ctx, "docker", args...)
	if err != nil {
		return nil, err
	}
	var services []string
	for line := range strings.Lines(string(out)) {
		f := strings.Fields(line)
		if len(f) != 3 {
			return nil, fmt.Errorf("docker container inspect printed %q, want a service, a count and a time", line)
		}
		count, err := strconv.Atoi(f[1])
		if err != nil {
			return nil, fmt.Errorf("the restarts of %s: %w", f[0], err)
		}
		started, err := time.Parse(time.RFC3339Nano, f[2])
		if err != nil {
			return nil, fmt.Errorf("the start of %s: %w", f[0], err)
		}
		if count > 0 && now.Sub(started) < restartWindow {
			services = append(services, f[0])
		}
	}
	return services, nil
}
