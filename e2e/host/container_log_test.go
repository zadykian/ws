package host

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 9. A container of main's sends a log record to the bridge's collector.
// It reaches SigNoz under main's name, which main's collector sets.

const (
	// logBound bounds the wait for the record in SigNoz, which main's collector batches.
	logBound = time.Minute
	// logStep is how often the wait asks SigNoz.
	logStep = 5 * time.Second
)

// logExport is a container's script that sends its stdin, an OTLP/gRPC frame, to the collector on
// the address $1, and prints the reply's headers.
const logExport = `apk add -q --no-cache curl
curl --silent --show-error --max-time 10 --http2-prior-knowledge \
    --header "content-type: application/grpc" --header "te: trailers" --data-binary @- \
    --dump-header - --output /dev/null \
    "http://$1:4317/opentelemetry.proto.collector.logs.v1.LogsService/Export"`

// grpcStatusOK matches the trailer of a gRPC reply that succeeded.
var grpcStatusOK = regexp.MustCompile(`(?im)^grpc-status: 0[[:space:]]*$`)

// containerLog sends a record whose body holds a token from a container of main's, then seeks it
// in SigNoz under main's name.
func containerLog(t *testing.T) {
	t.Helper()
	raw := make([]byte, 4)
	_, err := rand.Read(raw)
	halt(t, err)
	body := "ws-check-" + hex.EncodeToString(raw)
	e2e.Check(t, "9 a container's log record is taken at the bridge address on 4317", func(ctx context.Context) error {
		bridge, err := text(ctx, inMain("docker", "network", "inspect", "-f", "{{(index .IPAM.Config 0).Gateway}}", "bridge")...)
		if err != nil {
			return err
		}
		r := e2e.Cmd{Args: inMain("docker", "run", "--rm", "-i", alpine, "sh", "-ec", logExport, "sh", bridge),
			Bound: pullBound, Stdin: strings.NewReader(string(logFrame(body, time.Now())))}.Run(ctx)
		if grpcStatusOK.MatchString(r.Stdout) {
			return nil
		}
		if err := r.Exits(0); err != nil {
			return err
		}
		return fmt.Errorf("the reply holds no trailer grpc-status: 0, but %q", r.Stdout)
	})
	e2e.Check(t, "9 SigNoz shows the record under host.name main", func(ctx context.Context) error {
		query := "SELECT count() FROM signoz_logs.distributed_logs_v2 WHERE body = '" + body +
			"' AND resources_string['host.name'] = 'main'"
		return e2e.Poll(ctx, logBound, logStep, func(ctx context.Context) error {
			got, err := text(ctx, clickhouse(query)...)
			if err != nil {
				return err
			}
			if n, err := strconv.Atoi(got); err != nil || n != 1 {
				return fmt.Errorf("SigNoz holds %q records of %s under main", got, body)
			}
			return nil
		})
	})
}

// logFrame gives a gRPC frame of an ExportLogsServiceRequest that holds one record, the body at
// the time: a flag byte, the length, and the request's protobuf.
func logFrame(body string, at time.Time) []byte {
	value := protoField(1, []byte(body))
	record := binary.LittleEndian.AppendUint64([]byte{0x09}, uint64(at.UnixNano()))
	record = append(record, protoField(5, value)...)
	request := protoField(1, protoField(2, protoField(2, record)))
	frame := binary.BigEndian.AppendUint32([]byte{0}, uint32(len(request))) //nolint:gosec // a request of bytes
	return append(frame, request...)
}

// protoField gives the protobuf field of the number whose wire type is a length's, with its bytes.
func protoField(number uint64, data []byte) []byte {
	out := binary.AppendUvarint(nil, number<<3|2)
	out = binary.AppendUvarint(out, uint64(len(data)))
	return append(out, data...)
}

func TestLogFrameIsTheShellsFrame(t *testing.T) {
	t.Parallel()
	// The frame that the real machine's guest.sh built by hand for the body ws-check-0a1b2c3d at
	// the time 0x0102030405060708 ns.
	want := "0000000024" + "0a22" + "1220" + "121e" + "09" + "0807060504030201" + "2a13" + "0a11" +
		hex.EncodeToString([]byte("ws-check-0a1b2c3d"))
	if got := hex.EncodeToString(logFrame("ws-check-0a1b2c3d", time.Unix(0, 0x0102030405060708))); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
