package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
)

// TestSharesFileJSONContract reads a file from the legacy store and verifies the format after an update.
func TestSharesFileJSONContract(t *testing.T) {
	store, dir := newStore(t)
	path := filepath.Join(dir, "projectshares", string(projectID)+".json")
	records := `[{"id":"1f2e3d4c","tokenHash":"digest","port":3000,"label":"client demo","createdBy":"owner@example.com","createdAt":10,"expiresAt":20,"revokedAt":30},{"id":"1234abcd","tokenHash":"","port":3000,"createdAt":0,"expiresAt":0}]`
	if err := os.WriteFile(path, []byte(`{"shares":`+records+`,"updatedAt":40}`), 0600); err != nil {
		t.Fatal(err)
	}
	want := []projectshare.Record{
		{ID: "1f2e3d4c", TokenHash: "digest", Port: 3000, Label: "client demo",
			CreatedBy: "owner@example.com", CreatedAt: 10, ExpiresAt: 20, RevokedAt: 30},
		{ID: "1234abcd", Port: 3000},
	}
	_, err := store.Update(context.Background(), projectID, func(found []projectshare.Record) ([]projectshare.Record, error) {
		if !reflect.DeepEqual(found, want) {
			t.Fatalf("loaded records = %#v, want %#v", found, want)
		}
		return found, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Shares    json.RawMessage `json:"shares"`
		UpdatedAt int64           `json:"updatedAt"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := json.Compact(&got, saved.Shares); err != nil {
		t.Fatal(err)
	}
	if got.String() != records || saved.UpdatedAt <= 40 {
		t.Fatalf("saved file = %s", raw)
	}
}

func TestStorePreservesMissingAndEmptyRecordLists(t *testing.T) {
	store, dir := newStore(t)
	path := filepath.Join(dir, "projectshares", string(projectID)+".json")
	for _, records := range []string{"null", "[]"} {
		if err := os.WriteFile(path, []byte(`{"shares":`+records+`}`), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := store.List(context.Background(), projectID)
		if err != nil || len(got) != 0 || (got == nil) != (records == "null") {
			t.Fatalf("List for %s = %#v, %v", records, got, err)
		}
	}
}
