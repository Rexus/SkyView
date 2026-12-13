package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
)

const assistanceRoute = "/api/help/assistance"

func TestAssistancePreferenceValidationAndRevisions(t *testing.T) {
	workspace := t.TempDir()
	handler := New(workspace).Handler()
	call := func(method, body, revision string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return callAssistanceTestAPI(t, handler, method, assistanceRoute, "", "", "", body, revision, status)
	}
	defaults := readAssistanceTestResponse(t, call("GET", "", "", http.StatusOK))
	if defaults.Settings.Mode != "tips" || len(defaults.Settings.Disciplines) != 0 ||
		defaults.Revision != assistanceDefaultRevision {
		t.Fatalf("unexpected default settings: %+v", defaults)
	}

	for _, invalid := range []string{
		`{}`,
		`{"mode":"overview"}`,
		`{"mode":"custom","disciplines":{"history":"tips"}}`,
		`{"mode":"custom","disciplines":{"architecture":"professional"}}`,
		`{"mode":"tips","provenance":"someone else"}`,
		`{"mode":"tips"} true`,
		`{"mode":"tips"}` + strings.Repeat(" ", assistancePreferenceSize),
	} {
		call("PUT", invalid, defaults.Revision, http.StatusBadRequest)
	}
	call("PUT", `{"mode":"guided"}`, "", http.StatusConflict)
	path := filepath.Join(workspace, assistancePreferencePath)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("reading defaults or rejecting a request created a preference file: %v", err)
	}

	const custom = `{"mode":"custom","disciplines":{"methodology":"tips","git":"off","verification":"guided"}}`
	saved := readAssistanceTestResponse(t, call("PUT", custom, defaults.Revision, http.StatusOK))
	if saved.Settings.Mode != "custom" || saved.Settings.Disciplines["git"] != "off" ||
		saved.Revision == "" || saved.Revision == defaults.Revision {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}
	call("PUT", `{"mode":"guided"}`, defaults.Revision, http.StatusConflict)
	handler = New(workspace).Handler()
	reopened := readAssistanceTestResponse(t, call("GET", "", "", http.StatusOK))
	if reopened.Settings.Mode != "custom" || reopened.Settings.Disciplines["verification"] != "guided" ||
		reopened.Revision != saved.Revision {
		t.Fatalf("restart or rejected write changed the saved settings: %+v", reopened)
	}
	professional := readAssistanceTestResponse(t, call("PUT",
		`{"mode":"professional","disciplines":{"git":"off"}}`, saved.Revision, http.StatusOK))
	if professional.Settings.Mode != "professional" || professional.Settings.Disciplines["git"] != "off" ||
		professional.Revision == saved.Revision {
		t.Fatalf("current revision did not apply the new preference: %+v", professional)
	}
}

func TestAssistancePreferenceSerializesConcurrentUpdates(t *testing.T) {
	handler := New(t.TempDir()).Handler()
	start := make(chan struct{})
	statuses := make(chan int, 2)
	for _, body := range []string{`{"mode":"guided"}`, `{"mode":"professional"}`} {
		go func() {
			<-start
			request := httptest.NewRequest(http.MethodPut, assistanceRoute, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("If-Match", assistanceDefaultRevision)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			statuses <- response.Code
		}()
	}
	close(start)
	first, second := <-statuses, <-statuses
	if (first != http.StatusOK || second != http.StatusConflict) &&
		(first != http.StatusConflict || second != http.StatusOK) {
		t.Fatalf("concurrent saves with the same revision returned %d and %d", first, second)
	}
}

func TestHostedAssistancePreferencesStayOutsideProjectExports(t *testing.T) {
	workspace := t.TempDir()
	accounts := writeTestAccounts(t, `[{"name":"root","password":"`+testRootPassword+
		`"},{"name":"alice","password":"`+testUserPassword+`"}]`)
	handler, err := NewHosted(workspace, accounts, testPublicURL)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, user, origin, body, revision string, status int) *httptest.ResponseRecorder {
		t.Helper()
		password := testUserPassword
		if user == "root" {
			password = testRootPassword
		}
		return callAssistanceTestAPI(t, handler, method, testPublicURL+path, user, password, origin, body, revision, status)
	}

	call("GET", assistanceRoute, "", "", "", "", http.StatusUnauthorized)
	call("PUT", assistanceRoute, "alice", "https://other.example.com", `{"mode":"guided"}`, assistanceDefaultRevision,
		http.StatusForbidden)
	const workspaceExport = "/api/projects/workspace/export"
	const workspaceMethodology = "/api/projects/workspace/methodology"
	const fixture = `{"name":"AssistanceFixture.sysml","content":"package AssistanceFixture { part def Reading; part reading : Reading; }"}`
	for _, account := range []string{"root", "alice"} {
		call("POST", "/api/projects/workspace/files", account, testPublicURL, fixture, "", http.StatusCreated)
	}
	methodology := call("GET", workspaceMethodology, "root", "", "", "", http.StatusOK).Body.Bytes()
	if !bytes.Equal(methodology, call("GET", workspaceMethodology, "alice", "", "", "", http.StatusOK).Body.Bytes()) {
		t.Fatal("both accounts must start with identical project settings")
	}
	rootExport := call("GET", workspaceExport, "root", "", "", "", http.StatusOK).Body.Bytes()
	aliceExport := call("GET", workspaceExport, "alice", "", "", "", http.StatusOK).Body.Bytes()
	root := readAssistanceTestResponse(t, call("PUT", assistanceRoute, "root", testPublicURL, `{"mode":"professional"}`,
		assistanceDefaultRevision, http.StatusOK))
	alice := readAssistanceTestResponse(t, call("PUT", assistanceRoute, "alice", testPublicURL,
		`{"mode":"custom","disciplines":{"requirements":"guided","git":"off"}}`, assistanceDefaultRevision, http.StatusOK))
	call("PUT", assistanceRoute, "alice", testPublicURL, `{"mode":"guided"}`, root.Revision, http.StatusConflict)

	handler, err = NewHosted(workspace, accounts, testPublicURL)
	if err != nil {
		t.Fatal(err)
	}
	currentRoot := readAssistanceTestResponse(t, call("GET", assistanceRoute, "root", "", "", "", http.StatusOK))
	currentAlice := readAssistanceTestResponse(t, call("GET", assistanceRoute, "alice", "", "", "", http.StatusOK))
	if currentRoot.Settings.Mode != "professional" || currentRoot.Revision != root.Revision ||
		currentAlice.Settings.Mode != "custom" || currentAlice.Settings.Disciplines["requirements"] != "guided" ||
		currentAlice.Revision != alice.Revision {
		t.Fatalf("account isolation or restart persistence failed: root=%+v alice=%+v", currentRoot, currentAlice)
	}
	if !bytes.Equal(rootExport, call("GET", workspaceExport, "root", "", "", "", http.StatusOK).Body.Bytes()) ||
		!bytes.Equal(aliceExport, call("GET", workspaceExport, "alice", "", "", "", http.StatusOK).Body.Bytes()) {
		t.Fatal("account preferences changed the workspace exports")
	}
	for _, account := range []string{"root", "alice"} {
		if !bytes.Equal(methodology, call("GET", workspaceMethodology, account, "", "", "", http.StatusOK).Body.Bytes()) {
			t.Fatalf("assistance preferences changed the shared project settings for %s", account)
		}
	}
	if os.Getenv("SKYVIEW_NATIVE_TESTS") == "1" {
		const check = "/api/projects/workspace/files/AssistanceFixture.sysml/validate-native"
		var sourceRevision string
		for _, account := range []string{"root", "alice"} {
			response := call("POST", check, account, testPublicURL, "", "", http.StatusOK)
			var result standards.Result
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Status != "passed" || result.SourceSHA256 == "" {
				t.Fatalf("native validation under %s assistance preferences did not pass: %s", account, response.Body)
			}
			if sourceRevision != "" && result.SourceSHA256 != sourceRevision {
				t.Fatal("the two accounts did not validate the same model snapshot")
			}
			sourceRevision = result.SourceSHA256
		}
	}
	for _, accountRoot := range []string{workspace, filepath.Join(workspace, ".skyview", "users", "alice")} {
		if _, err := os.Stat(filepath.Join(accountRoot, assistancePreferencePath)); err != nil {
			t.Fatalf("preference was not saved in its account workspace: %v", err)
		}
		if _, err := os.Stat(filepath.Join(accountRoot, tourPreferencePath)); !os.IsNotExist(err) {
			t.Fatalf("saving assistance also changed the tour preference: %v", err)
		}
	}
}

func callAssistanceTestAPI(t *testing.T, handler http.Handler, method, path, user, password, origin, body, revision string, status int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		request.SetBasicAuth(user, password)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if revision != "" {
		request.Header.Set("If-Match", revision)
	}
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s as %q: %d, want %d: %s", method, path, user, response.Code, status, response.Body)
	}
	return response
}

func readAssistanceTestResponse(t *testing.T, response *httptest.ResponseRecorder) assistancePreference {
	t.Helper()
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("assistance preferences must be private")
	}
	var result assistancePreference
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
