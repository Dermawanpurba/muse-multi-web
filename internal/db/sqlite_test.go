package db

import (
	"context"
	"encoding/json"
	"testing"
)

func TestEmptyListsSerializeAsJSONArray(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	accounts, err := store.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("ListAccounts failed: %v", err)
	}
	logs, err := store.ListSyncLogs(ctx, 30)
	if err != nil {
		t.Fatalf("ListSyncLogs failed: %v", err)
	}

	accJSON, err := json.Marshal(accounts)
	if err != nil || string(accJSON) != "[]" {
		t.Fatalf("expected accounts JSON '[]', got %q (err=%v)", string(accJSON), err)
	}
	logsJSON, err := json.Marshal(logs)
	if err != nil || string(logsJSON) != "[]" {
		t.Fatalf("expected logs JSON '[]', got %q (err=%v)", string(logsJSON), err)
	}
}
