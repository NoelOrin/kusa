package comp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckModUpdatesModrinth(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/version_files":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"oldhash": map[string]any{
					"id": "ver-old", "project_id": "proj-1", "version_number": "1.0",
					"version_type": "release", "files": []map[string]any{{"url": "https://example.invalid/old.jar", "filename": "mod-1.0.jar", "size": 10, "hashes": map[string]string{"sha1": "oldhash"}}},
				},
			})
		case "/v2/version_files/update":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["algorithm"] != "sha1" || len(body["loaders"].([]any)) != 1 || body["loaders"].([]any)[0] != "fabric" {
				t.Errorf("unexpected update body: %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"oldhash": map[string]any{
					"id": "ver-new", "project_id": "proj-1", "version_number": "2.0",
					"version_type": "release", "files": []map[string]any{{"url": "https://example.invalid/new.jar", "filename": "mod-2.0.jar", "size": 20, "hashes": map[string]string{"sha1": "newhash"}}},
				},
			})
		case "/v2/projects":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "proj-1", "title": "Mod One", "project_type": "mod"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	store := NewCacheStore(t.TempDir())
	client, err := New(Options{Store: store, API: &APIClient{
		HTTPClient: srv.Client(), ModrinthBaseURL: srv.URL, CurseForgeBaseURL: srv.URL + "/cf", MaxAttempts: 1,
	}})
	if err != nil {
		t.Fatal(err)
	}
	updates, err := client.CheckModUpdates(ctx, []LocalModFile{
		{FileName: "mod-1.0.jar", SHA1: "oldhash"},
		{FileName: "unknown.jar", SHA1: "unknownhash"},
	}, "1.20.4", "fabric")
	if err != nil {
		t.Fatalf("CheckModUpdates: %v", err)
	}
	if len(updates) != 2 {
		t.Fatalf("updates = %+v", updates)
	}
	first := updates[0]
	if first.Source == "" || !first.HasUpdate || first.ProjectTitle != "Mod One" || first.LatestVersion != "2.0" || first.LatestFileID != "ver-new" || first.LatestURL == "" || first.LatestSHA1 != "newhash" {
		t.Fatalf("first update = %+v", first)
	}
	if updates[1].Source != "" || updates[1].HasUpdate {
		t.Fatalf("unknown mod should be unmatched: %+v", updates[1])
	}
}
