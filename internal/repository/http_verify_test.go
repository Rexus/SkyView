package repository

import (
	"path"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestVerifyHTTPContractsChecksPublishedStructure(t *testing.T) {
	const matching = `{
		"openapi": "3.1.1",
		"info": {"title": "health", "version": "1.0.0-test"},
		"paths": {"/health": {"get": {
			"operationId": "getHealth",
			"responses": {"200": {
				"description": "Independent fixture description",
				"content": {"application/json": {"schema": {"type": "boolean"}}}
			}}
		}}}
	}`
	for _, tt := range []struct {
		name        string
		before      string
		after       string
		rule        string
		wantSubject string
	}{
		{name: "structural match"},
		{name: "different path", before: `"/health"`, after: `"/elsewhere"`,
			rule: "openapi-path-missing", wantSubject: "Health::Service::probe"},
		{name: "additional endpoint", before: `"paths": {`, after: `"paths": {"/other": {},`,
			rule: "openapi-path-extra", wantSubject: "Health::Service"},
		{name: "wrong method spelling", before: `"get":`, after: `"GET":`,
			rule: "openapi-method", wantSubject: "Health::Service::probe"},
		{name: "different operation", before: `"getHealth"`, after: `"unexpectedHealth"`,
			rule: "openapi-operation", wantSubject: "Health::Service::probe"},
		{name: "missing 200", before: `"200":`, after: `"201":`,
			rule: "openapi-response", wantSubject: "Health::Service::probe"},
		{name: "wrong media type", before: `"application/json"`, after: `"text/plain"`,
			rule: "openapi-content", wantSubject: "Health::Service::probe"},
		{name: "wrong scalar", before: `"boolean"`, after: `"integer"`,
			rule: "openapi-schema", wantSubject: "Health::Service::probe"},
		{name: "overwritten duplicate key", before: `"type": "boolean"`, after: `"type": "integer", "type": "boolean"`,
			rule: "openapi-schema", wantSubject: "Health::Service::probe"},
		{name: "schema reference", before: `"type": "boolean"`, after: `"$ref": "#/components/schemas/Boolean"`,
			rule: "openapi-schema", wantSubject: "Health::Service::probe"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			directory := projects.Directory{Path: t.TempDir()}
			file := path.Join(GeneratedDirectory, "health", "openapi.json")
			data := matching
			if tt.before != "" {
				data = strings.Replace(data, tt.before, tt.after, 1)
				if data == matching {
					t.Fatal("fixture did not change")
				}
			}
			if err := directory.CreateFile(file, []byte(data), 0o644, 0o755); err != nil {
				t.Fatal(err)
			}
			findings, err := VerifyHTTPContracts(directory, healthHTTPContract())
			if err != nil {
				t.Fatal(err)
			}
			if tt.rule == "" {
				if len(findings) != 0 {
					t.Fatalf("matching contract reported drift: %+v", findings)
				}
				return
			}
			for _, finding := range findings {
				if finding.Rule == tt.rule && finding.Subject == tt.wantSubject && finding.File == file {
					return
				}
			}
			t.Fatalf("missing %s for %s: %+v", tt.rule, tt.wantSubject, findings)
		})
	}
}

func TestVerifyHTTPContractsReportsMissingDocument(t *testing.T) {
	findings, err := VerifyHTTPContracts(projects.Directory{Path: t.TempDir()}, healthHTTPContract())
	if err != nil || len(findings) != 1 || findings[0].Rule != "openapi-file" {
		t.Fatalf("expected a missing-document finding, got %+v: %v", findings, err)
	}
}

func TestVerifyHTTPContractsStructuredOperations(t *testing.T) {
	const matching = `{
		"openapi": "3.1.1",
		"info": {"title": "ordering", "version": "1.0.0-test"},
		"paths": {
			"/orders": {
				"get": {
					"operationId": "listOrders",
					"parameters": [
						{"name": "ready", "in": "query", "required": false, "schema": {"type": "boolean"}},
						{"name": "cursor", "in": "query", "required": true, "schema": {"type": "integer"}}
					],
					"responses": {"200": {
						"description": "Orders",
						"content": {"application/json": {"schema": {
							"type": "object", "additionalProperties": false,
							"properties": {"count": {"type": "integer"}, "banner": {"type": "string"}},
							"required": ["count"]
						}}}
					}}
				},
				"post": {
					"operationId": "placeOrder",
					"requestBody": {"required": true, "content": {"application/json": {"schema": {
						"type": "object", "additionalProperties": false,
						"properties": {"sku": {"type": "string"}, "total": {"type": "number"}},
						"required": ["sku"]
					}}}},
					"responses": {"201": {
						"description": "Created",
						"content": {"application/json": {"schema": {"type": "boolean"}}}
					}}
				}
			},
			"/ack": {"post": {
				"operationId": "acknowledge", "responses": {"204": {"description": "Acknowledged"}}
			}}
		}
	}`
	service := httpService{module: "ordering", routes: []HTTPRoute{
		{
			OperationID: "listOrders", Path: "/orders", Method: "GET", RequestBinding: "query", SuccessStatus: 200,
			RequestFields:  []HTTPField{{Name: "cursor", Type: "Integer", Required: true}, {Name: "ready", Type: "Boolean"}},
			ResponseFields: []HTTPField{{Name: "banner", Type: "String"}, {Name: "count", Type: "Integer", Required: true}},
		},
		{
			OperationID: "placeOrder", Path: "/orders", Method: "POST", RequestBinding: "json", SuccessStatus: 201,
			RequestFields: []HTTPField{{Name: "sku", Type: "String", Required: true}, {Name: "total", Type: "Real"}},
			ResponseType:  "Boolean",
		},
		{OperationID: "acknowledge", Path: "/ack", Method: "POST", SuccessStatus: 204},
	}}
	const owner = "Store::Ordering"
	const file = "generated/aac/ordering/openapi.json"
	subjects := map[[2]string]string{
		{owner, "listOrders"}:  owner + "::list",
		{owner, "placeOrder"}:  owner + "::place",
		{owner, "acknowledge"}: owner + "::acknowledge",
	}
	for _, tt := range []struct {
		name        string
		before      string
		after       string
		rule        string
		wantSubject string
	}{
		{name: "matching GET and POST share path"},
		{name: "wrong query location", before: `"in": "query"`, after: `"in": "header"`,
			rule: "openapi-query", wantSubject: owner + "::list"},
		{name: "query null is not false", before: `"required": false`, after: `"required": null`,
			rule: "openapi-query", wantSubject: owner + "::list"},
		{name: "duplicate query parameter", before: `"name": "ready"`, after: `"name": "cursor"`,
			rule: "openapi-query", wantSubject: owner + "::list"},
		{name: "open JSON request schema", before: `"type": "object", "additionalProperties": false,
						"properties": {"sku"`, after: `"type": "object", "additionalProperties": true,
						"properties": {"sku"`, rule: "openapi-request-body", wantSubject: owner + "::place"},
		{name: "optional required JSON property", before: `"required": ["sku"]`, after: `"required": []`,
			rule: "openapi-request-body", wantSubject: owner + "::place"},
		{name: "duplicate required JSON property", before: `"required": ["sku"]`, after: `"required": ["sku", "sku"]`,
			rule: "openapi-request-body", wantSubject: owner + "::place"},
		{name: "unknown required JSON property", before: `"required": ["count"]`, after: `"required": ["count", "extra"]`,
			rule: "openapi-schema", wantSubject: owner + "::list"},
		{name: "wrong 201 status", before: `"201":`, after: `"200":`,
			rule: "openapi-response", wantSubject: owner + "::place"},
		{name: "204 incorrectly has a body", before: `"description": "Acknowledged"`, after: `"description": "Acknowledged", "content": {}`,
			rule: "openapi-response", wantSubject: owner + "::acknowledge"},
		{name: "missing one method on shared path", before: `"post": {
					"operationId": "placeOrder"`, after: `"put": {
					"operationId": "placeOrder"`, rule: "openapi-method", wantSubject: owner + "::place"},
		{name: "extra method", before: `"/orders": {`, after: `"/orders": {"delete": {},`,
			rule: "openapi-method-extra", wantSubject: owner},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := matching
			if tt.before != "" {
				data = strings.Replace(data, tt.before, tt.after, 1)
				if data == matching {
					t.Fatal("fixture did not change")
				}
			}
			findings := verifyOpenAPI(owner, file, service, subjects, []byte(data))
			if tt.rule == "" && len(findings) == 0 {
				return
			}
			for _, finding := range findings {
				if finding.Rule == tt.rule && finding.Subject == tt.wantSubject && finding.File == file {
					return
				}
			}
			t.Fatalf("unexpected findings for %q and %q: %+v", tt.rule, tt.wantSubject, findings)
		})
	}
}

func healthHTTPContract() Contract {
	service := standards.NativeRealizationElement{QualifiedName: "Health::Service", Kind: "PartDefinition"}
	port := standards.NativeRealizationElement{
		QualifiedName: "Health::Service::probe", Owner: service.QualifiedName, Kind: "PortUsage",
		Payload: []standards.NativeRealizationMember{{Direction: "out", Type: "ScalarValues::Boolean"}},
	}
	return Contract{Mappings: []Mapping{
		{Kind: realizationFamily + "Core::Implementation", Subject: service, Properties: map[string]standards.RealizationValue{
			"module":   {Kind: "string", Value: "health"},
			"language": {Kind: "enumeration", Value: realizationFamily + "Core::ImplementationLanguage::go"},
		}},
		{Kind: realizationFamily + "Core::InterfaceBinding", Subject: port, Properties: map[string]standards.RealizationValue{
			"protocol": {Kind: "enumeration", Value: realizationFamily + "Core::InterfaceProtocol::http"},
			"endpoint": {Kind: "string", Value: "/health"},
		}},
		{Kind: realizationFamily + "HTTP::OpenAPIOperation", Subject: port, Properties: map[string]standards.RealizationValue{
			"method":      {Kind: "enumeration", Value: realizationFamily + "HTTP::Method::get"},
			"operationId": {Kind: "string", Value: "getHealth"},
		}},
	}}
}
