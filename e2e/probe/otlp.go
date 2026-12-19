package probe

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// otlpBound bounds a container's export, whose curl comes from Alpine's mirrors first.
const otlpBound = 2 * time.Minute

// otlpExport is a container's script that sends an empty OTLP export, a frame of no bytes, to
// the address $1 and port $2, and prints the reply's headers.
const otlpExport = `apk add -q --no-cache curl
printf "\0\0\0\0\0" | curl --silent --show-error --max-time 10 --http2-prior-knowledge \
    --header "content-type: application/grpc" --header "te: trailers" --data-binary @- \
    --dump-header - --output /dev/null \
    "http://$1:$2/opentelemetry.proto.collector.logs.v1.LogsService/Export"`

// grpcOK matches the trailer of a gRPC reply that succeeded.
var grpcOK = regexp.MustCompile(`(?i)^grpc-status: 0[[:space:]]*$`)

// Bridge gives the address of Docker's bridge, where the collector takes the containers' OTLP.
func Bridge(ctx context.Context) (string, error) {
	r := e2e.Run(ctx, "docker", "network", "inspect", "-f", "{{(index .IPAM.Config 0).Gateway}}", "bridge")
	return r.Text(), r.Exits(0)
}

// OTLPTaken holds where a container of image sends an empty OTLP/gRPC export to the collector's
// port 4317 on the bridge, and the reply's trailers say 0.
func OTLPTaken(ctx context.Context, image, bridge string) error {
	if err := export(ctx, image, bridge, "4317"); err != nil {
		return fmt.Errorf("a container's OTLP/gRPC export to %s:4317 was not taken: %w", bridge, err)
	}
	return nil
}

// OTLPHTTPShut holds where the same export to port 4318 fails, as no socket listens there for
// OTLP/HTTP.
func OTLPHTTPShut(ctx context.Context, image, bridge string) error {
	err := export(ctx, image, bridge, "4318")
	if err == nil {
		return fmt.Errorf("a container reached %s:4318, where no socket listens", bridge)
	}
	if errors.Is(err, e2e.ErrBound) {
		return err
	}
	return nil
}

// export holds where the container's export to the port gets a reply whose trailers say 0. Its
// exit is not read where the reply says so, as the shell's pipe into grep did not read curl's.
func export(ctx context.Context, image, bridge, port string) error {
	r := e2e.Cmd{Args: []string{"docker", "run", "--rm", image, "sh", "-ec", otlpExport, "sh", bridge, port},
		Bound: otlpBound}.Run(ctx)
	if granted(r.Stdout) {
		return nil
	}
	if err := r.Exits(0); err != nil {
		return err
	}
	return fmt.Errorf("the reply holds no trailer grpc-status: 0, but %q", r.Stdout)
}

// granted holds where the headers hold a line of gRPC's status 0.
func granted(headers string) bool {
	for line := range strings.Lines(headers) {
		if grpcOK.MatchString(strings.TrimSuffix(line, "\n")) {
			return true
		}
	}
	return false
}
