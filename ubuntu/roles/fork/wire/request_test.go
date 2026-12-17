package wire

import "testing"

func TestRequestRefusesAnUnknownField(t *testing.T) {
	t.Parallel()
	var r Request
	if err := Decode([]byte(`{"op":"list","caller":"other"}`), &r); err == nil {
		t.Error("a request with a field of its own naming a caller was taken")
	}
	if err := Decode([]byte(`{"op":"list"} {"op":"reload"}`), &r); err == nil {
		t.Error("two JSON values were taken as one request")
	}
	if err := Decode([]byte(`{"op":"list"}`), &r); err != nil || r.Op != "list" {
		t.Errorf("Decode = %v, %+v", err, r)
	}
}

func TestCallMarshalsItsArguments(t *testing.T) {
	t.Parallel()
	data, err := Call(OpReload, ReloadRequest{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	var r Request
	var args ReloadRequest
	if err := Decode(data, &r); err != nil || r.Op != "reload" {
		t.Fatalf("Decode = %v, %+v", err, r)
	}
	if err := Decode(r.Args, &args); err != nil || !args.Check {
		t.Errorf("args = %+v, %v", args, err)
	}
	if bare, _ := Call(OpList, nil); string(bare) != `{"op":"list"}` {
		t.Errorf("a call with no arguments = %s", bare)
	}
}
