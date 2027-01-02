package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The OTLP requests that the cases send, as protobuf built by hand, since an e2e test imports the
// standard library alone. The fields' numbers are those of opentelemetry-proto.

// otlpSignal is a signal's path of OTLP/HTTP and its method of OTLP/gRPC.
type otlpSignal struct{ path, method string }

var (
	otlpLogs   = otlpSignal{"/v1/logs", "/opentelemetry.proto.collector.logs.v1.LogsService/Export"}
	otlpTraces = otlpSignal{"/v1/traces", "/opentelemetry.proto.collector.trace.v1.TraceService/Export"}
)

// grpcStatusOK matches the trailer of a gRPC reply that succeeded.
var grpcStatusOK = regexp.MustCompile(`(?im)^grpc-status: 0[[:space:]]*$`)

// grpcExport gives the curl that sends its stdin, a gRPC frame, to the collector at the address and
// prints the reply's headers and trailers.
func grpcExport(address string, signal otlpSignal) []string {
	return []string{"curl", "--silent", "--show-error", "--max-time", "10", "--http2-prior-knowledge",
		"--header", "content-type: application/grpc", "--header", "te: trailers", "--data-binary", "@-",
		"--dump-header", "-", "--output", "/dev/null", "http://" + address + signal.method}
}

// exportTaken holds where the command, which sends its stdin by grpcExport, gets a reply to the request
// whose trailers say 0. Its exit is not read where they do.
func exportTaken(ctx context.Context, cmd e2e.Cmd, request []byte) error {
	cmd.Stdin = bytes.NewReader(grpcFrame(request))
	r := cmd.Run(ctx)
	if grpcStatusOK.MatchString(r.Stdout) {
		return nil
	}
	if err := r.Exits(0); err != nil {
		return err
	}
	return fmt.Errorf("the reply holds no trailer grpc-status: 0, but %q", r.Stdout)
}

// grpcFrame gives the request's gRPC frame: a flag byte, the length, and the request.
func grpcFrame(request []byte) []byte {
	frame := binary.BigEndian.AppendUint32([]byte{0}, uint32(len(request))) //nolint:gosec // a request of bytes
	return append(frame, request...)
}

// otlpRequest gives the export request of one resource, whose attributes are resource, with the
// records, each a log record or each a span.
func otlpRequest(resource []byte, records ...[]byte) []byte {
	var scope, of []byte
	for _, record := range records {
		scope = append(scope, protoField(2, record)...)
	}
	if resource != nil {
		of = protoField(1, protoField(1, resource))
	}
	return protoField(1, append(of, protoField(2, scope)...))
}

// logRecord gives the log record of the body at the time.
func logRecord(body string, at time.Time, attributes ...[]byte) []byte {
	record := slices.Concat(protoFixed(1, uint64(at.UnixNano())), protoField(5, textValue(body)))
	for _, a := range attributes {
		record = append(record, protoField(6, a)...)
	}
	return record
}

// span gives a span of the name, whose ids are 16 and 8 bytes. It starts at the time and lasts 1 ms.
func span(name string, trace, id []byte, at time.Time, attributes ...[]byte) []byte {
	const internal = 1
	record := slices.Concat(protoField(1, trace), protoField(2, id), protoField(5, []byte(name)),
		[]byte{6 << 3, internal}, protoFixed(7, uint64(at.UnixNano())),
		protoFixed(8, uint64(at.Add(time.Millisecond).UnixNano())))
	for _, a := range attributes {
		record = append(record, protoField(9, a)...)
	}
	return record
}

// attribute gives the key's attribute, whose value is textValue's or listValue's.
func attribute(key string, value []byte) []byte {
	return slices.Concat(protoField(1, []byte(key)), protoField(2, value))
}

func textValue(text string) []byte { return protoField(1, []byte(text)) }

// listValue gives the value of a list that holds the text alone.
func listValue(text string) []byte { return protoField(5, protoField(1, textValue(text))) }

// protoField gives the protobuf field of the number whose wire type is a length's, with its bytes.
func protoField(number uint64, data []byte) []byte {
	out := binary.AppendUvarint(nil, number<<3|2)
	out = binary.AppendUvarint(out, uint64(len(data)))
	return append(out, data...)
}

// protoFixed gives the protobuf field of the number that holds v in 8 bytes.
func protoFixed(number, v uint64) []byte {
	return binary.LittleEndian.AppendUint64(binary.AppendUvarint(nil, number<<3|1), v)
}

// text16 is a text of 16 bytes, whose hex the frames' tests hold.
const text16 = "ws-check-0a1b2c3"

func TestALogsFrameIsItsBytes(t *testing.T) {
	t.Parallel()
	at := time.Unix(0, 0x0102030405060708)
	body := hex.EncodeToString([]byte(text16))
	for name, c := range map[string]struct {
		request []byte
		want    string
	}{
		"a record alone": {otlpRequest(nil, logRecord(text16, at)),
			"0000000023" + "0a21" + "121f" + "121d" + "09" + "0807060504030201" + "2a12" + "0a10" + body},
		"a resource, and a list in the record": {
			otlpRequest(attribute("a", textValue("b")), logRecord(text16, at, attribute("c", listValue("d")))),
			"000000003d" + "0a3b" + "0a0a" + "0a08" + "0a0161" + "1203" + "0a0162" +
				"122d" + "122b" + "09" + "0807060504030201" + "2a12" + "0a10" + body +
				"320c" + "0a0163" + "1207" + "2a05" + "0a03" + "0a0164"},
	} {
		if got := hex.EncodeToString(grpcFrame(c.request)); got != c.want {
			t.Errorf("%s: got %s, want %s", name, got, c.want)
		}
	}
}

func TestATracesFrameIsItsBytes(t *testing.T) {
	t.Parallel()
	at := time.Unix(0, 0x0102030405060708)
	got := hex.EncodeToString(grpcFrame(otlpRequest(nil, span("n", []byte(text16), []byte(text16[:8]), at, attribute("a", textValue("b"))))))
	// The end is the start and 1,000,000 ns, 0x0f4240.
	want := "0000000043" + "0a41" + "123f" + "123d" + "0a10" + hex.EncodeToString([]byte(text16)) +
		"1208" + hex.EncodeToString([]byte(text16[:8])) + "2a016e" + "3001" + "39" + "0807060504030201" +
		"41" + "4849150504030201" + "4a08" + "0a0161" + "1203" + "0a0162"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
