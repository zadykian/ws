package guest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// alpine is the image of the containers that the cases run, by its tag and digest. e2e/host's
// cases pin the same, and a bump by hand changes both.
const alpine = "alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a"

// web is a container's web server on its port 80, by netcat.
const web = `while true; do printf "HTTP/1.0 200 OK\r\n\r\nhi\n" | nc -l -p 80; done`

const (
	// pullBound bounds a pull of the image, which waits on Docker's registry.
	pullBound = 90 * time.Second
	// upBound bounds the wait for a port that a container has just published: the shell's 30
	// tries a second apart, each fetch up to its 5 seconds.
	upBound = 30 * (5*time.Second + e2e.Step)
)

// docker checks main's Docker image store, and the mirrors that the host pushed
// (ubuntu/roles/docker/README.md#the-image-store-and-the-mirrors). Then a container's run, the
// pull first, as a run of an image not yet pulled warns.
func docker(t *testing.T) {
	t.Helper()
	e2e.Script(t, "main's Docker reads the host's mirrors", func(t *testing.T) {
		e2e.Check(t, "main's Docker takes the containerd image store", func(ctx context.Context) error {
			status, err := text(ctx, "docker", "info", "--format", "{{ .DriverStatus }}")
			if err == nil && !strings.Contains(status, "io.containerd.snapshotter.v1") {
				err = fmt.Errorf("docker info's DriverStatus %q names no io.containerd.snapshotter.v1", status)
			}
			return err
		})
		e2e.Check(t, "main holds a hosts.toml a mirror", func(context.Context) error {
			return errors.Join(fileHolds("/etc/docker/certs.d/ghcr.io/hosts.toml", "http://127.0.0.1:14402"),
				fileHolds("/etc/docker/certs.d/docker.io/hosts.toml", "https://registry-1.docker.io"))
		})
	})
	e2e.Must(t, "docker pulls the image", func(ctx context.Context) error {
		return e2e.Cmd{Args: []string{"docker", "pull", "-q", alpine}, Bound: pullBound}.Run(ctx).Exits(0)
	})
	e2e.Check(t, "docker runs a container", ran("docker", "run", "--rm", alpine, "true"))
	e2e.Check(t, "a container reaches the internet",
		ran("docker", "run", "--rm", alpine, "wget", "-qO", "/dev/null", "--timeout=10", "http://example.com"))
}

// fileHolds holds where the file holds text.
func fileHolds(file, text string) error {
	body, err := os.ReadFile(file) //nolint:gosec // a file of ws's that the case names
	if err != nil {
		return err
	}
	if !strings.Contains(string(body), text) {
		return fmt.Errorf("%s lacks %s", file, text)
	}
	return nil
}

// ports checks where a published port answers. One published with no address goes on loopback,
// as a guest holds no filter (ubuntu/roles/docker/README.md#published-ports). It answers on the
// host, not on the address of another network. The control publishes on every address, which the
// lab reaches. The control has a name of its own: Docker removes a stopped --rm container a moment
// after its stop returns, and refuses the name until then.
func ports(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	serve := func(name, publish string) {
		e2e.Fatal(t, e2e.Run(ctx, "docker", "run", "-d", "--rm", "--name", name, "-p", publish, alpine, "sh", "-c", web).Exits(0))
	}
	stop := func(name string) { e2e.Fatal(t, e2e.Run(ctx, "docker", "stop", "-t", "0", name).Exits(0)) }
	serve("ws-web-all", "0.0.0.0:8083:80")
	e2e.Check(t, "a port published on every address answers on loopback", up("http://127.0.0.1:8083/"))
	e2e.Check(t, "a port published on every address answers on another network", ran(lab("http://10.250.0.1:8083/")...))
	stop("ws-web-all")
	serve("ws-web", "8082:80")
	e2e.Check(t, "a port published with no address answers on loopback", up("http://127.0.0.1:8082/"))
	e2e.Check(t, "a port published with no address answers on another network", refused(lab("http://10.250.0.1:8082/")...))
	stop("ws-web")
	serve("ws-probe", "127.0.0.1:18080:80")
	address, err := text(ctx, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", "ws-probe")
	e2e.Fatal(t, err)
	e2e.Check(t, "root reaches a container's address", up("http://"+address+"/"))
	e2e.Check(t, "root reaches a published port", ran(fetch("http://127.0.0.1:18080/")...))
	stop("ws-probe")
}

// fetch gives the command that gets the URL and fails on an HTTP error, within 5 seconds.
func fetch(url string) []string {
	return []string{"curl", "--silent", "--fail", "--max-time", "5", "--output", "/dev/null", url}
}

// lab gives the command that fetches the URL from the lab's network.
func lab(url string) []string {
	return append([]string{"ip", "netns", "exec", "lab"}, fetch(url)...)
}

// up is a case that waits for the URL to answer.
func up(url string) func(context.Context) error {
	return func(ctx context.Context) error {
		return e2e.Poll(ctx, upBound, e2e.Step, ran(fetch(url)...))
	}
}
