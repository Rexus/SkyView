package repository

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestGenerateHTTPServiceMatchesContract(t *testing.T) {
	routes := []HTTPRoute{
		{OperationID: "listItems", Path: "/items", Method: "GET", ResponseType: "Integer"},
		{OperationID: "isReady", Path: "/", Method: "get", ResponseType: "Boolean"},
		{OperationID: "readProfile", Path: "/profile", Method: "Get", ResponseType: "String"},
		{OperationID: "readPrice", Path: "/price", Method: "GET", ResponseType: "Real"},
	}
	reversed := slices.Clone(routes)
	slices.Reverse(reversed)
	for _, tt := range []struct {
		language string
		source   string
		paths    []string
	}{
		{language: "go", source: "main.go", paths: []string{"go.mod", "main.go", "openapi.json"}},
		{language: "python", source: "app.py", paths: []string{"app.py", "openapi.json"}},
		{language: "cSharp", source: "Program.cs", paths: []string{"Program.cs", "Service.csproj", "openapi.json"}},
	} {
		t.Run(tt.language, func(t *testing.T) {
			files, err := GenerateHTTPService("catalog", tt.language, routes)
			if err != nil {
				t.Fatal(err)
			}
			if received := slices.Sorted(maps.Keys(files)); !slices.Equal(received, tt.paths) {
				t.Fatalf("generated paths = %v, want %v", received, tt.paths)
			}
			again, err := GenerateHTTPService("catalog", tt.language, reversed)
			if err != nil || !maps.EqualFunc(files, again, bytes.Equal) {
				t.Fatalf("route reordering changed generated files: %v", err)
			}
			checkHTTPContract(t, files["openapi.json"])
			source := string(files[tt.source])
			for _, literal := range []string{
				`"127.0.0.1:8080"`, `"SKYVIEW_AAC_LISTEN"`, `"application/json"`,
				`"/"`, `"true"`, `"/items"`, `"0"`, `"/price"`, `"0.0"`, `"/profile"`, `"\"\""`,
			} {
				if !strings.Contains(source, literal) {
					t.Errorf("generated %s is missing %q", tt.source, literal)
				}
			}
			if tt.language == "go" {
				if _, err := parser.ParseFile(token.NewFileSet(), tt.source, source, parser.AllErrors); err != nil {
					t.Fatalf("parse generated Go server: %v", err)
				}
			}
		})
	}
}

func checkHTTPContract(t *testing.T, data []byte) {
	t.Helper()
	type mediaType struct {
		Schema struct {
			Type string `json:"type"`
		} `json:"schema"`
	}
	type response struct {
		Description string               `json:"description"`
		Content     map[string]mediaType `json:"content"`
	}
	type operation struct {
		ID          string              `json:"operationId"`
		Responses   map[string]response `json:"responses"`
		RequestBody json.RawMessage     `json:"requestBody"`
	}
	var document struct {
		Version string                          `json:"openapi"`
		Paths   map[string]map[string]operation `json:"paths"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse OpenAPI: %v", err)
	}
	if document.Version != "3.1.1" || len(document.Paths) != 4 {
		t.Fatalf("unexpected OpenAPI document: %s", data)
	}
	for _, tt := range []struct{ path, id, schemaType string }{
		{"/", "isReady", "boolean"},
		{"/items", "listItems", "integer"},
		{"/price", "readPrice", "number"},
		{"/profile", "readProfile", "string"},
	} {
		path := document.Paths[tt.path]
		get := path["get"]
		success := get.Responses["200"]
		if len(path) != 1 || get.ID != tt.id || get.RequestBody != nil ||
			success.Description == "" || success.Content["application/json"].Schema.Type != tt.schemaType {
			t.Errorf("unexpected OpenAPI GET %s: %+v", tt.path, get)
		}
	}
}

func TestGenerateHTTPServiceRejectsUnsupportedRoutes(t *testing.T) {
	valid := HTTPRoute{OperationID: "readItem", Path: "/items", Method: "GET", ResponseType: "Integer"}
	for _, tt := range []struct {
		name   string
		change func(*HTTPRoute)
	}{
		{name: "templated path", change: func(route *HTTPRoute) { route.Path = "/items/{id}" }},
		{name: "absolute URL", change: func(route *HTTPRoute) { route.Path = "http://example.test/items" }},
		{name: "encoded path", change: func(route *HTTPRoute) { route.Path = "/%69tems" }},
		{name: "dot segments", change: func(route *HTTPRoute) { route.Path = "/other/../items" }},
		{name: "trailing slash", change: func(route *HTTPRoute) { route.Path = "/items/" }},
		{name: "query", change: func(route *HTTPRoute) { route.Path = "/items?limit=1" }},
		{name: "non-GET", change: func(route *HTTPRoute) { route.Method = "POST" }},
		{name: "non-scalar response", change: func(route *HTTPRoute) { route.ResponseType = "Item" }},
		{name: "invalid operation", change: func(route *HTTPRoute) { route.OperationID = "read\nItem" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			route := valid
			tt.change(&route)
			if files, err := GenerateHTTPService("catalog", "go", []HTTPRoute{route}); err == nil || files != nil {
				t.Fatalf("unsupported route generated %v, error %v", files, err)
			}
		})
	}
	for _, pair := range []HTTPRoute{
		{OperationID: "otherID", Path: "/ITEMS", Method: "GET", ResponseType: "Integer"},
		{OperationID: "READITEM", Path: "/separate", Method: "GET", ResponseType: "Integer"},
	} {
		if _, err := GenerateHTTPService("catalog", "go", []HTTPRoute{valid, pair}); err == nil {
			t.Errorf("ambiguous route was accepted: %+v", pair)
		}
	}
	if _, err := GenerateHTTPService("catalog", "rust", []HTTPRoute{valid}); err == nil {
		t.Error("accepted a language without an HTTP adapter")
	}
	if _, err := GenerateHTTPService("../catalog", "go", []HTTPRoute{valid}); err == nil {
		t.Error("accepted a non-portable module identifier")
	}
}

func TestGenerateHTTPServiceStructuredContract(t *testing.T) {
	queryFields := []HTTPField{{Name: "sku", Type: "String", Required: true}, {Name: "available", Type: "Boolean"}}
	input := []HTTPField{{Name: "count", Type: "Integer", Required: true}, {Name: "sku", Type: "String", Required: true}}
	output := []HTTPField{{Name: "reference", Type: "String"}, {Name: "confirmed", Type: "Boolean", Required: true}}
	routes := []HTTPRoute{
		{OperationID: "order", Path: "/items", Method: "Post", RequestBinding: "json", RequestFields: input,
			ResponseFields: output, SuccessStatus: 201},
		{OperationID: "catalog", Path: "/items", Method: "Get", RequestBinding: "query", RequestFields: queryFields,
			ResponseType: "Real"},
		{OperationID: "flush", Path: "/flush", Method: "Post", SuccessStatus: 204},
	}
	var openAPI []byte
	for language, source := range map[string]string{"go": "main.go", "python": "app.py", "cSharp": "Program.cs"} {
		t.Run(language, func(t *testing.T) {
			files, err := GenerateHTTPService("catalog", language, routes)
			if err != nil {
				t.Fatal(err)
			}
			if openAPI == nil {
				openAPI = files["openapi.json"]
			} else if !bytes.Equal(openAPI, files["openapi.json"]) {
				t.Fatal("contract differs across HTTP target languages")
			}
			body := strconv.Quote(`{"confirmed":true,"reference":""}`)
			generated := string(files[source])
			if !strings.Contains(generated, body) || !strings.Contains(generated, `"POST"`) {
				t.Fatalf("generated %s lacks the typed POST stub", source)
			}
			if language == "go" {
				if _, err := parser.ParseFile(token.NewFileSet(), source, generated, parser.AllErrors); err != nil {
					t.Fatalf("parse generated Go server: %v", err)
				}
			}
		})
	}
	if queryFields[0].Name != "sku" || output[0].Name != "reference" || routes[0].Method != "Post" {
		t.Fatal("generation mutated its input")
	}
	var doc struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Required bool                       `json:"required"`
				Content  map[string]json.RawMessage `json:"content"`
			} `json:"requestBody"`
			Parameters []struct {
				Name     string `json:"name"`
				Location string `json:"in"`
				Required bool   `json:"required"`
				Schema   struct {
					Type string `json:"type"`
				} `json:"schema"`
			} `json:"parameters"`
			Responses map[string]struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(openAPI, &doc); err != nil {
		t.Fatal(err)
	}
	items := doc.Paths["/items"]
	get, post := items["get"], items["post"]
	if len(items) != 2 || len(get.Parameters) != 2 || get.RequestBody.Content != nil || len(post.Parameters) != 0 ||
		!post.RequestBody.Required || len(post.Responses) != 1 {
		t.Fatalf("incorrect method or binding: %s", openAPI)
	}
	if a, b := get.Parameters[0], get.Parameters[1]; a.Name != "available" || a.Location != "query" ||
		a.Required || a.Schema.Type != "boolean" || b.Name != "sku" || !b.Required || b.Schema.Type != "string" {
		t.Fatalf("incorrect query fields: %+v", get.Parameters)
	}
	checkStructuredSchema(t, post.RequestBody.Content["application/json"], []string{"count", "sku"}, map[string]string{"count": "integer", "sku": "string"})
	checkStructuredSchema(t, post.Responses["201"].Content["application/json"], []string{"confirmed"}, map[string]string{"confirmed": "boolean", "reference": "string"})
	empty, ok := doc.Paths["/flush"]["post"].Responses["204"]
	if !ok || empty.Content != nil {
		t.Fatalf("incorrect no-content response: %s", openAPI)
	}
}

func checkStructuredSchema(t *testing.T, data json.RawMessage, required []string, properties map[string]string) {
	t.Helper()
	var content struct {
		Schema struct {
			Type       string `json:"type"`
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
			Required             []string `json:"required"`
			AdditionalProperties *bool    `json:"additionalProperties"`
		} `json:"schema"`
	}
	if err := json.Unmarshal(data, &content); err != nil {
		t.Fatal(err)
	}
	schema := content.Schema
	if schema.Type != "object" || len(schema.Properties) != len(properties) || !slices.Equal(schema.Required, required) ||
		schema.AdditionalProperties == nil || *schema.AdditionalProperties {
		t.Fatalf("incorrect object schema: %s", data)
	}
	for name, kind := range properties {
		if schema.Properties[name].Type != kind {
			t.Errorf("incorrect type of field %q: %s", name, data)
		}
	}
}

func TestGenerateHTTPServiceRefusesInvalidStructuredRoutes(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*HTTPRoute)
	}{
		{name: "implicit POST success", change: func(route *HTTPRoute) { route.SuccessStatus = 0 }},
		{name: "unsupported success", change: func(route *HTTPRoute) { route.SuccessStatus = 202 }},
		{name: "body at 204", change: func(route *HTTPRoute) { route.SuccessStatus = 204 }},
		{name: "JSON GET", change: func(route *HTTPRoute) { route.Method, route.SuccessStatus = "GET", 200 }},
		{name: "query POST", change: func(route *HTTPRoute) { route.RequestBinding = "query" }},
		{name: "missing binding", change: func(route *HTTPRoute) { route.RequestBinding = "" }},
		{name: "conflicting response", change: func(route *HTTPRoute) { route.ResponseType = "Integer" }},
		{name: "duplicate request fields", change: func(route *HTTPRoute) {
			route.RequestFields = append(route.RequestFields, HTTPField{Name: "Sku", Type: "String"})
		}},
		{name: "invalid field name", change: func(route *HTTPRoute) {
			route.ResponseFields = []HTTPField{{Name: "confirm.now", Type: "Boolean"}}
		}},
		{name: "invalid field type", change: func(route *HTTPRoute) {
			route.ResponseFields = []HTTPField{{Name: "confirmed", Type: "Part"}}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			route := HTTPRoute{
				OperationID: "placeOrder", Path: "/items", Method: "POST", RequestBinding: "json", SuccessStatus: 201,
				RequestFields:  []HTTPField{{Name: "sku", Type: "String", Required: true}},
				ResponseFields: []HTTPField{{Name: "confirmed", Type: "Boolean"}},
			}
			tt.change(&route)
			if files, err := GenerateHTTPService("catalog", "go", []HTTPRoute{route}); err == nil || files != nil {
				t.Fatalf("invalid contract generated %v, error %v", files, err)
			}
		})
	}
}

func TestGenerateHTTPServiceJSONBoundary(t *testing.T) {
	mediaType := regexp.MustCompile(`(?i)\A` + jsonMediaTypePattern + `\z`)
	for _, sample := range []struct {
		header string
		valid  bool
	}{
		{header: "application/json", valid: true},
		{header: "Application/JSON; charset=UTF-8", valid: true},
		{header: "application/json \t;\tCHARSET = \"UTF-8\"", valid: true},
		{header: "application/json; charset=utf-16"},
		{header: "application/json; charset=utf-8; charset=utf-8"},
		{header: "application/json; extra=1"},
		{header: "application/json;"},
		{header: "application/json; charset=\"utf-8"},
		{header: "application/json, application/json"},
		{header: "application/json\n"},
		{header: "application/problem+json"},
		{header: ""},
	} {
		if mediaType.MatchString(sample.header) != sample.valid {
			t.Errorf("media type %q acceptance must be %t", sample.header, sample.valid)
		}
	}

	route := HTTPRoute{
		OperationID: "placeOrder", Path: "/items", Method: "POST", RequestBinding: "json", SuccessStatus: 204,
		RequestFields: []HTTPField{{Name: "sku", Type: "String", Required: true}},
	}
	for _, tt := range []struct {
		language, source string
		guards           []string
	}{
		{"go", "main.go", []string{`r.Header.Values("Content-Type")`, "len(types) != 1", "!validUnicodeEscapes(data)"}},
		{"python", "app.py", []string{`self.headers.get_all("Content-Type", [])`, "len(types) != 1",
			"not SURROGATE.search(value)", "if SURROGATE.search(name)"}},
		{"cSharp", "Program.cs", []string{`request.Headers["Content-Type"]`, "types.Count != 1",
			"name = property.Name;", "return value.GetString() is not null;", "catch (InvalidOperationException)"}},
	} {
		t.Run(tt.language, func(t *testing.T) {
			files, err := GenerateHTTPService("catalog", tt.language, []HTTPRoute{route})
			if err != nil {
				t.Fatal(err)
			}
			source := string(files[tt.source])
			for _, snippet := range append(tt.guards, jsonMediaTypePattern) {
				if !strings.Contains(source, snippet) {
					t.Errorf("generated %s lacks guard %q", tt.source, snippet)
				}
			}
		})
	}
}
