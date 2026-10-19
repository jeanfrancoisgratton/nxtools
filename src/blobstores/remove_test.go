// nxtools
// Integration-style tests for RemoveBlob against an in-process fake Nexus
// server, modeled after the fixture in tasks/fake_server_test.go.

package blobstores

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nxtools/env"
	"nxtools/shared"
)

// fakeBlobNexus serves GET /v1/blobstores and DELETE /v1/blobstores/{name}.
// inUse names stores Nexus itself refuses to delete, as it does for a store
// still referenced by a repository.
type fakeBlobNexus struct {
	blobs       []BlobStoreSummary
	inUse       map[string]bool
	deleteCalls []string
}

func newBlobTestFixture(t *testing.T, blobs ...BlobStoreSummary) *fakeBlobNexus {
	t.Helper()
	fn := &fakeBlobNexus{blobs: blobs, inUse: map[string]bool{}}
	srv := httptest.NewServer(http.HandlerFunc(fn.handle))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "JFG", "nxtools")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	b, _ := json.Marshal(env.EnvironmentStruct{NexusServerUrl: srv.URL, Username: "admin", Password: "admin123"})
	if err := os.WriteFile(filepath.Join(cfgDir, "defaultEnv.json"), b, 0600); err != nil {
		t.Fatalf("write env config: %v", err)
	}

	origEnvfile, origQuiet, origForce := shared.Envfile, shared.QuietOutput, ForceRemove
	shared.Envfile = "defaultEnv.json"
	shared.QuietOutput = true
	t.Cleanup(func() {
		shared.Envfile, shared.QuietOutput, ForceRemove = origEnvfile, origQuiet, origForce
	})
	return fn
}

func (fn *fakeBlobNexus) handle(w http.ResponseWriter, r *http.Request) {
	const prefix = "/service/rest/v1/blobstores"
	switch {
	case r.Method == http.MethodGet && r.URL.Path == prefix:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fn.blobs)
	case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, prefix+"/"):
		name := strings.TrimPrefix(r.URL.Path, prefix+"/")
		fn.deleteCalls = append(fn.deleteCalls, name)
		if fn.inUse[name] {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`Blob store (` + name + `) is in use by 1 repositories`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestRemoveBlob_EmptyIsDeleted(t *testing.T) {
	fn := newBlobTestFixture(t, BlobStoreSummary{Name: "alpineStore"})

	if err := RemoveBlob("alpineStore"); err != nil {
		t.Fatalf("RemoveBlob: %v", err)
	}
	if len(fn.deleteCalls) != 1 || fn.deleteCalls[0] != "alpineStore" {
		t.Fatalf("expected one DELETE for alpineStore, got %v", fn.deleteCalls)
	}
}

func TestRemoveBlob_NonEmptyRefusedWithoutForce(t *testing.T) {
	fn := newBlobTestFixture(t, BlobStoreSummary{Name: "alpineStore", BlobCount: 12})

	err := RemoveBlob("alpineStore")
	if err == nil {
		t.Fatal("expected a non-empty blob store to be refused")
	}
	if !strings.Contains(err.Message, "--force") {
		t.Errorf("expected the error to mention --force, got %q", err.Message)
	}
	if len(fn.deleteCalls) != 0 {
		t.Fatalf("expected no DELETE call, got %v", fn.deleteCalls)
	}
}

func TestRemoveBlob_NonEmptyDeletedWithForce(t *testing.T) {
	fn := newBlobTestFixture(t, BlobStoreSummary{Name: "alpineStore", BlobCount: 12})
	ForceRemove = true

	if err := RemoveBlob("alpineStore"); err != nil {
		t.Fatalf("RemoveBlob --force: %v", err)
	}
	if len(fn.deleteCalls) != 1 || fn.deleteCalls[0] != "alpineStore" {
		t.Fatalf("expected one DELETE for alpineStore, got %v", fn.deleteCalls)
	}
}

func TestRemoveBlob_ForceStillReportsNexusRefusal(t *testing.T) {
	fn := newBlobTestFixture(t, BlobStoreSummary{Name: "alpineStore", BlobCount: 12})
	fn.inUse["alpineStore"] = true
	ForceRemove = true

	err := RemoveBlob("alpineStore")
	if err == nil {
		t.Fatal("expected Nexus's refusal to be returned")
	}
	if !strings.Contains(err.Message, "in use") {
		t.Errorf("expected Nexus's response body in the error, got %q", err.Message)
	}
}

func TestRemoveBlob_UnknownIsAnError(t *testing.T) {
	fn := newBlobTestFixture(t, BlobStoreSummary{Name: "alpineStore"})

	if err := RemoveBlob("doesNotExist"); err == nil {
		t.Fatal("expected an error for a nonexistent blob store")
	}
	if len(fn.deleteCalls) != 0 {
		t.Fatalf("expected no DELETE call, got %v", fn.deleteCalls)
	}
}
