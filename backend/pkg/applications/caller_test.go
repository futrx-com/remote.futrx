package applications

import (
	"bytes"
	"encoding/gob"
	"encoding/json"
	"testing"
)

func TestCallerCanReadsGrantedActions(t *testing.T) {
	caller := Caller{Permissions: []string{"share", "project-use"}}
	if !caller.Can("share") || caller.Can("delete") || caller.Can("") || (Caller{}).Can("share") {
		t.Fatalf("Can = wrong for %+v", caller)
	}
}

// oldCaller is Caller as backends compiled before Permissions existed see it.
type oldCaller struct {
	Email   string
	IsAdmin bool
}

// net/rpc carries Request through gob, which skips fields the receiver lacks
// and zeroes fields the sender lacks, so old and new hosts and backends mix.
func TestCallerPermissionsCrossTheWireBothWays(t *testing.T) {
	var wire bytes.Buffer
	sent := Caller{Email: "u@example.com", IsAdmin: true, Permissions: []string{"share"}}
	if err := gob.NewEncoder(&wire).Encode(sent); err != nil {
		t.Fatal(err)
	}
	var received Caller
	if err := gob.NewDecoder(bytes.NewReader(wire.Bytes())).Decode(&received); err != nil || !received.Can("share") || received.Email != sent.Email {
		t.Fatalf("new to new: %+v %v", received, err)
	}
	var old oldCaller
	if err := gob.NewDecoder(bytes.NewReader(wire.Bytes())).Decode(&old); err != nil || old.Email != sent.Email || !old.IsAdmin {
		t.Fatalf("new host to old backend: %+v %v", old, err)
	}
	wire.Reset()
	if err := gob.NewEncoder(&wire).Encode(oldCaller{Email: "o@example.com"}); err != nil {
		t.Fatal(err)
	}
	var fromOld Caller
	if err := gob.NewDecoder(&wire).Decode(&fromOld); err != nil || fromOld.Email != "o@example.com" || fromOld.Permissions != nil {
		t.Fatalf("old host to new backend: %+v %v", fromOld, err)
	}
	encoded, _ := json.Marshal(Caller{Email: "u"})
	if string(encoded) != `{"email":"u","isAdmin":false}` {
		t.Fatalf("json without grants = %s", encoded)
	}
}
