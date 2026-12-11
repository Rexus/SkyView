package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestRelationshipDeletionProtectsNativeAliasTarget(t *testing.T) {
	const file, sibling = "Plant.sysml", "Client.sysml"
	const wire = "    dependency wire from sender to receiver;\n"
	const source = `package Plant {
    part sender;
    part receiver;
` + wire + `}
package Other {
    part sender;
    part receiver;
` + wire + `}
`
	const client = `package Client {
    private import Plant::*;
    alias shortcut for wire;
}
`

	root := t.TempDir()
	for name, content := range map[string]string{file: source, sibling: client} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app := New(root)
	handler := app.Handler()
	request := func(method, suffix, id string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/files/"+file+"/element"+suffix+"?id="+url.QueryEscape(id), nil)
		req.Header.Set("If-Match", revisionOf(source))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, id, response.Code, want, response.Body)
		}
		return response
	}
	preview := request(http.MethodGet, "/delete-impact", "Plant::wire", http.StatusOK)
	var impact elementDeletionImpact
	if err := json.Unmarshal(preview.Body.Bytes(), &impact); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(impact.Blockers, []string{"Update references in Client.sysml before deleting this declaration."}) {
		t.Fatalf("native alias was not reported as an inbound reference: %+v", impact)
	}
	request(http.MethodDelete, "", "Plant::wire", http.StatusUnprocessableEntity)
	if unchanged, err := app.readFile(file); err != nil || unchanged != source {
		t.Fatalf("refused deletion modified the source: %s, %v", unchanged, err)
	}
	request(http.MethodDelete, "", "Other::wire", http.StatusOK)
	updated, err := app.readFile(file)
	if want := source[:strings.LastIndex(source, wire)] + "}\n"; err != nil || updated != want {
		t.Fatalf("deleting the unrelated namesake changed the wrong source: %s, %v", updated, err)
	}
	if unchanged, err := app.readFile(sibling); err != nil || unchanged != client {
		t.Fatalf("deleting the unrelated namesake modified the alias: %s, %v", unchanged, err)
	}

	t.Run("pinned Pilot", func(t *testing.T) {
		if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
			t.Skip("requires installed pinned native checker")
		}
		runner := standards.NewRunner(standards.DefaultHome(), "java")
		const missingPlant, missingClient = "MissingPlant.sysml", "MissingClient.sysml"
		// Check the linked and broken controls in disjoint namespaces so the
		// native checker can validate and resolve them in one session.
		replacePlant := strings.NewReplacer("package Plant", "package MissingPlant", "package Other", "package OtherControl")
		replaceClient := strings.NewReplacer("package Client", "package MissingClient", "import Plant::", "import MissingPlant::")
		files := map[string]string{
			file:          updated,
			sibling:       client,
			missingPlant:  replacePlant.Replace(strings.Replace(source, wire, "", 1)),
			missingClient: replaceClient.Replace(client),
		}
		result, index, err := runner.CheckSource(context.Background(), files, sibling)
		if err != nil || result.Status != "failed" || result.FilesChecked != len(files) || len(result.Diagnostics) != 1 {
			t.Fatalf("expected a single native error for the removed alias target: %+v %v", result, err)
		}
		diag := result.Diagnostics[0]
		if diag.File != missingClient || diag.Severity != "error" || !strings.Contains(diag.Message, "wire") {
			t.Fatalf("removing the true target did not fail native validation at the alias: %+v %v", result, err)
		}
		target := slices.IndexFunc(index.Symbols, func(symbol standards.SourceSymbol) bool {
			return symbol.QualifiedName == "Plant::wire" && symbol.Location != nil && symbol.Location.File == file
		})
		start := strings.Index(client, "wire;")
		if target < 0 || !slices.ContainsFunc(index.Sites, func(site standards.SourceSite) bool {
			return site.File == sibling && site.From == start && site.To == start+len("wire") && site.Symbol == index.Symbols[target].ID
		}) {
			t.Fatal("native checker did not bind the retained alias to Plant::wire")
		}
	})
}
