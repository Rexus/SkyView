package repository

import (
	"encoding/json"
	"fmt"
	"go/format"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// HTTPRoute is an explicitly selected scalar or structured HTTP operation.
type HTTPRoute struct {
	OperationID    string
	Path           string
	Method         string
	ResponseType   string
	RequestBinding string
	RequestFields  []HTTPField
	ResponseFields []HTTPField
	SuccessStatus  int
}

type HTTPField struct {
	Name     string
	Type     string
	Required bool
}

var (
	httpRoutePath   = regexp.MustCompile(`^/[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~-]+)*$`)
	httpOperationID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,79}$`)
)

type httpStubValue struct {
	schemaType string
	body       string
}

var httpStubValues = map[string]httpStubValue{
	"Boolean": {schemaType: "boolean", body: "true"},
	"Integer": {schemaType: "integer", body: "0"},
	"Real":    {schemaType: "number", body: "0.0"},
	"String":  {schemaType: "string", body: `""`},
}

// GenerateHTTPService returns generated source and a matching OpenAPI document.
// The caller chooses how to publish the files.
func GenerateHTTPService(module, language string, routes []HTTPRoute) (map[string][]byte, error) {
	if !moduleName.MatchString(module) {
		return nil, fmt.Errorf("HTTP service module needs a portable identifier")
	}
	if len(routes) == 0 {
		return nil, fmt.Errorf("HTTP service needs at least one route")
	}
	routes, err := normalizeHTTPRoutes(routes)
	if err != nil {
		return nil, err
	}
	if language != "go" && language != "python" && language != "cSharp" {
		return nil, fmt.Errorf("unsupported HTTP service language %q", language)
	}
	table := renderHTTPTable(language, routes)
	files := make(map[string][]byte, 3)
	switch language {
	case "go":
		files["go.mod"] = []byte("module example.invalid/skyview-aac/" + module + "\n\ngo 1.25\n")
		source, err := format.Source([]byte(goHTTPStart + table + goHTTPEnd))
		if err != nil {
			return nil, fmt.Errorf("format generated HTTP service: %w", err)
		}
		files["main.go"] = source
	case "python":
		files["app.py"] = []byte(pythonHTTPStart + table + pythonHTTPEnd)
	case "cSharp":
		files["Service.csproj"] = []byte(cSharpHTTPProject)
		files["Program.cs"] = []byte(cSharpHTTPStart + table + cSharpHTTPEnd)
	}
	openAPI, err := encodeOpenAPI(module, routes)
	if err != nil {
		return nil, err
	}
	files["openapi.json"] = openAPI
	return files, nil
}

func normalizeHTTPRoutes(routes []HTTPRoute) ([]HTTPRoute, error) {
	routes = slices.Clone(routes)
	spellings := make(map[string]string, len(routes))
	paths := make(map[[2]string]bool, len(routes))
	operations := make(map[string]bool, len(routes))
	for i := range routes {
		route := &routes[i]
		if !httpOperationID.MatchString(route.OperationID) {
			return nil, fmt.Errorf("invalid HTTP operation ID %q", route.OperationID)
		}
		if len(route.Path) > 256 || path.Clean(route.Path) != route.Path || (route.Path != "/" && !httpRoutePath.MatchString(route.Path)) {
			return nil, fmt.Errorf("HTTP operation %s needs a literal URL path", route.OperationID)
		}
		if err := normalizeHTTPOperation(route); err != nil {
			return nil, fmt.Errorf("HTTP operation %s: %w", route.OperationID, err)
		}
		pathKey, operationKey := strings.ToLower(route.Path), strings.ToLower(route.OperationID)
		request := [2]string{route.Method, pathKey}
		if previous := spellings[pathKey]; previous != "" && previous != route.Path {
			return nil, fmt.Errorf("conflicting HTTP path spellings %q and %q", previous, route.Path)
		}
		if paths[request] || operations[operationKey] {
			return nil, fmt.Errorf("duplicate HTTP method and path or operation ID for %s", route.OperationID)
		}
		spellings[pathKey] = route.Path
		paths[request], operations[operationKey] = true, true
	}
	slices.SortFunc(routes, func(a, b HTTPRoute) int {
		if order := strings.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		return strings.Compare(a.Method, b.Method)
	})
	return routes, nil
}

func normalizeHTTPOperation(route *HTTPRoute) error {
	route.Method = strings.ToUpper(route.Method)
	if route.Method != "GET" && route.Method != "POST" {
		return fmt.Errorf("unsupported method %q", route.Method)
	}
	if route.SuccessStatus == 0 && route.Method == "GET" {
		route.SuccessStatus = 200
	}
	if route.SuccessStatus != 200 && route.SuccessStatus != 204 && !(route.Method == "POST" && route.SuccessStatus == 201) {
		return fmt.Errorf("select a supported success status for %s", route.Method)
	}
	switch route.RequestBinding {
	case "":
		if len(route.RequestFields) != 0 {
			return fmt.Errorf("request fields require a binding")
		}
	case "query":
		if route.Method != "GET" {
			return fmt.Errorf("query binding requires GET")
		}
	case "json":
		if route.Method != "POST" {
			return fmt.Errorf("JSON binding requires POST")
		}
	default:
		return fmt.Errorf("unsupported request binding %q", route.RequestBinding)
	}
	if route.ResponseType != "" {
		if _, known := httpStubValues[route.ResponseType]; !known {
			return fmt.Errorf("unsupported response type %q", route.ResponseType)
		}
	}
	hasFields := len(route.ResponseFields) > 0
	hasScalar := route.ResponseType != ""
	if route.SuccessStatus == 204 && (hasFields || hasScalar) {
		return fmt.Errorf("status 204 requires an empty response")
	}
	if route.SuccessStatus != 204 && hasFields == hasScalar {
		return fmt.Errorf("success needs either a scalar response or response fields")
	}
	var err error
	if route.RequestFields, err = normalizeHTTPFields(route.RequestFields); err != nil {
		return fmt.Errorf("request: %w", err)
	}
	if route.ResponseFields, err = normalizeHTTPFields(route.ResponseFields); err != nil {
		return fmt.Errorf("response: %w", err)
	}
	return nil
}

func normalizeHTTPFields(fields []HTTPField) ([]HTTPField, error) {
	fields = slices.Clone(fields)
	names := make(map[string]bool, len(fields))
	for _, field := range fields {
		key := strings.ToLower(field.Name)
		if !httpOperationID.MatchString(field.Name) || names[key] {
			return nil, fmt.Errorf("invalid or duplicate field %q", field.Name)
		}
		if _, known := httpStubValues[field.Type]; !known {
			return nil, fmt.Errorf("unsupported type %q for field %s", field.Type, field.Name)
		}
		names[key] = true
	}
	slices.SortFunc(fields, func(a, b HTTPField) int { return strings.Compare(a.Name, b.Name) })
	return fields, nil
}

func renderHTTPTable(language string, routes []HTTPRoute) string {
	var table strings.Builder
	for i, route := range routes {
		target, method, binding := strconv.Quote(route.Path), strconv.Quote(route.Method), strconv.Quote(route.RequestBinding)
		body := strconv.Quote(stubResponse(route))
		if i == 0 || routes[i-1].Path != route.Path {
			switch language {
			case "cSharp":
				fmt.Fprintf(&table, "    [%s] = new(StringComparer.Ordinal)\n    {\n", target)
			default:
				fmt.Fprintf(&table, "    %s: {\n", target)
			}
		}
		fields := renderRequestFields(language, route.RequestFields)
		switch language {
		case "go":
			fmt.Fprintf(&table, "        %s: {%s, %d, %s, map[string]field{%s}},\n", method, binding, route.SuccessStatus, body, fields)
		case "python":
			fmt.Fprintf(&table, "        %s: (%s, %d, %s, {%s}),\n", method, binding, route.SuccessStatus, body, fields)
		case "cSharp":
			fmt.Fprintf(&table, "        [%s] = new(%s, %d, %s, new(StringComparer.Ordinal) {%s}),\n", method, binding, route.SuccessStatus, body, fields)
		}
		if i+1 == len(routes) || routes[i+1].Path != route.Path {
			table.WriteString("    },\n")
		}
	}
	return table.String()
}

func renderRequestFields(language string, fields []HTTPField) string {
	var source strings.Builder
	for _, field := range fields {
		name, kind := strconv.Quote(field.Name), strconv.Quote(field.Type)
		switch language {
		case "go":
			fmt.Fprintf(&source, "%s: {%s, %t}, ", name, kind, field.Required)
		case "python":
			required := "False"
			if field.Required {
				required = "True"
			}
			fmt.Fprintf(&source, "%s: (%s, %s), ", name, kind, required)
		case "cSharp":
			fmt.Fprintf(&source, "[%s] = new(%s, %t), ", name, kind, field.Required)
		}
	}
	return source.String()
}

func stubResponse(route HTTPRoute) string {
	if route.ResponseType != "" {
		return httpStubValues[route.ResponseType].body
	}
	if route.SuccessStatus == 204 {
		return ""
	}
	parts := make([]string, len(route.ResponseFields))
	for i, field := range route.ResponseFields {
		parts[i] = strconv.Quote(field.Name) + ":" + httpStubValues[field.Type].body
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func encodeOpenAPI(module string, routes []HTTPRoute) ([]byte, error) {
	paths := make(map[string]map[string]any, len(routes))
	for _, route := range routes {
		response := map[string]any{"description": "Deterministic placeholder response"}
		if route.SuccessStatus != 204 {
			var schema any
			if route.ResponseType == "" {
				schema = objectSchema(route.ResponseFields)
			} else {
				schema = map[string]string{"type": httpStubValues[route.ResponseType].schemaType}
			}
			response["content"] = jsonSchemaContent(schema)
		} else {
			response["description"] = "Successful response without content"
		}
		operation := map[string]any{
			"operationId": route.OperationID,
			"responses":   map[string]any{strconv.Itoa(route.SuccessStatus): response},
		}
		switch route.RequestBinding {
		case "query":
			parameters := make([]map[string]any, 0, len(route.RequestFields))
			for _, field := range route.RequestFields {
				parameters = append(parameters, map[string]any{
					"name": field.Name, "in": "query", "required": field.Required,
					"schema": map[string]string{"type": httpStubValues[field.Type].schemaType},
				})
			}
			operation["parameters"] = parameters
		case "json":
			operation["requestBody"] = map[string]any{
				"required": true, "content": jsonSchemaContent(objectSchema(route.RequestFields)),
			}
		}
		if paths[route.Path] == nil {
			paths[route.Path] = make(map[string]any)
		}
		paths[route.Path][strings.ToLower(route.Method)] = operation
	}
	data, err := json.MarshalIndent(map[string]any{
		"openapi": "3.1.1",
		"info":    map[string]string{"title": module, "version": "0.0.0-skyview-stub"},
		"paths":   paths,
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode generated OpenAPI: %w", err)
	}
	return append(data, '\n'), nil
}

func objectSchema(fields []HTTPField) map[string]any {
	properties := make(map[string]any, len(fields))
	var required []string
	for _, field := range fields {
		properties[field.Name] = map[string]string{"type": httpStubValues[field.Type].schemaType}
		if field.Required {
			required = append(required, field.Name)
		}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func jsonSchemaContent(schema any) map[string]any {
	return map[string]any{"application/json": map[string]any{"schema": schema}}
}

// Only UTF-8 JSON is supported. Accept its commonly sent charset spelling too.
const jsonMediaTypePattern = `[ \t]*application/json(?:[ \t]*;[ \t]*charset[ \t]*=[ \t]*(?:utf-8|\x22utf-8\x22))?[ \t]*`

const goHTTPStart = `// Generated by SkyView. This server returns placeholder responses.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type field struct {
	kind string
	required bool
}

type operation struct {
	binding string
	status int
	body string
	fields map[string]field
}

var routes = map[string]map[string]operation{
`

const goHTTPEnd = `}

func main() {
	listen := os.Getenv("SKYVIEW_AAC_LISTEN")
	if listen == "" {
		listen = "127.0.0.1:8080"
	}
	bind, err := netip.ParseAddrPort(listen)
	if err != nil || !bind.Addr().Is4() || bind.Port() == 0 || bind.String() != listen {
		log.Fatal("SKYVIEW_AAC_LISTEN must be a literal IPv4 address and port")
	}
	server := http.Server{
		Addr:              listen,
		Handler:           http.HandlerFunc(serve),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:      10 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func serve(w http.ResponseWriter, r *http.Request) {
	path, query, _ := strings.Cut(r.RequestURI, "?")
	methods := routes[path]
	if methods == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	selected, exists := methods[r.Method]
	if !exists {
		allowed := make([]string, 0, len(methods))
		for method := range methods {
			allowed = append(allowed, method)
		}
		sort.Strings(allowed)
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	switch selected.binding {
	case "query":
		if !validQuery(query, selected.fields) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	case "json":
		if status := checkJSON(r, selected.fields); status != 0 {
			w.WriteHeader(status)
			return
		}
	}
	if selected.status == http.StatusNoContent {
		w.WriteHeader(selected.status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(selected.status)
	fmt.Fprint(w, selected.body)
}

var numberSyntax = regexp.MustCompile("^-?(0|[1-9][0-9]*)([.][0-9]+)?([eE][+-]?[0-9]+)?$")

func validQuery(query string, fields map[string]field) bool {
	if query != "" {
		for _, pair := range strings.Split(query, "&") {
			if !strings.Contains(pair, "=") {
				return false
			}
		}
		for _, c := range query {
			if c >= 128 {
				return false
			}
		}
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	for name, items := range values {
		spec, known := fields[name]
		if !known || len(items) != 1 || !utf8.ValidString(items[0]) || !validText(spec.kind, items[0]) {
			return false
		}
	}
	for name, spec := range fields {
		if spec.required && len(values[name]) == 0 {
			return false
		}
	}
	return true
}

func validText(kind, value string) bool {
	switch kind {
	case "Boolean":
		return value == "true" || value == "false"
	case "Integer":
		return numberSyntax.MatchString(value) && !strings.ContainsAny(value, ".eE")
	case "Real":
		return numberSyntax.MatchString(value)
	case "String":
		return true
	default:
		return false
	}
}

const maxJSONBytes = 64 << 10

var jsonMediaType = regexp.MustCompile(` + "`(?i)\\A" + jsonMediaTypePattern + "\\z`" + `)

func checkJSON(r *http.Request, fields map[string]field) int {
	types := r.Header.Values("Content-Type")
	if len(types) != 1 || strings.IndexFunc(types[0], func(c rune) bool { return c > 127 }) >= 0 ||
		!jsonMediaType.MatchString(types[0]) {
		return http.StatusUnsupportedMediaType
	}
	if r.ContentLength > maxJSONBytes {
		return http.StatusRequestEntityTooLarge
	}
	if r.ContentLength <= 0 || len(r.TransferEncoding) != 0 {
		return http.StatusBadRequest
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBytes+1))
	if err != nil || int64(len(data)) != r.ContentLength || !utf8.Valid(data) ||
		!validUnicodeEscapes(data) || !validJSON(data, fields) {
		return http.StatusBadRequest
	}
	return 0
}

// encoding/json substitutes U+FFFD for unpaired surrogates. Refuse them
// before decoding to keep decoded JSON property names and strings exact.
func validUnicodeEscapes(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) {
			return false
		}
		if data[i] != 'u' {
			continue
		}
		if i+4 >= len(data) {
			return false
		}
		unit, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil || (unit >= 0xdc00 && unit <= 0xdfff) {
			return false
		}
		i += 4
		if unit < 0xd800 || unit > 0xdbff {
			continue
		}
		if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}

func validJSON(data []byte, fields map[string]field) bool {
	decoder := json.NewDecoder(bytes.NewReader(data))
	open, err := decoder.Token()
	if err != nil || open != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return false
		}
		name, named := key.(string)
		spec, known := fields[name]
		var raw json.RawMessage
		if !named || !known || seen[name] || decoder.Decode(&raw) != nil || !validJSONValue(spec.kind, string(raw)) {
			return false
		}
		seen[name] = true
	}
	close, err := decoder.Token()
	if err != nil || close != json.Delim('}') {
		return false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return false
	}
	for name, spec := range fields {
		if spec.required && !seen[name] {
			return false
		}
	}
	return true
}

func validJSONValue(kind, value string) bool {
	switch kind {
	case "String":
		return strings.HasPrefix(value, "\"")
	case "Integer":
		return numberSyntax.MatchString(value) && integralNumber(value)
	default:
		return validText(kind, value)
	}
}

func integralNumber(value string) bool {
	value = strings.ToLower(strings.TrimPrefix(value, "-"))
	mantissa, exponent, hasExponent := strings.Cut(value, "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := whole + fraction
	significant := strings.TrimRight(digits, "0")
	if significant == "" {
		return true
	}
	neededExponent := len(fraction) - (len(digits) - len(significant))
	if !hasExponent {
		return neededExponent <= 0
	}
	power, err := strconv.Atoi(exponent)
	if err != nil {
		return !strings.HasPrefix(exponent, "-")
	}
	return power >= neededExponent
}
`

const pythonHTTPStart = `# Generated by SkyView. This server returns placeholder responses.
from http.server import BaseHTTPRequestHandler, HTTPServer
from ipaddress import IPv4Address
import json
import os
import re
from urllib.parse import parse_qsl


ROUTES = {
`

const pythonHTTPEnd = `}


NUMBER_SYNTAX = re.compile(r"-?(0|[1-9][0-9]*)([.][0-9]+)?([eE][+-]?[0-9]+)?")
INVALID_ESCAPE = re.compile(r"%(?![0-9A-Fa-f]{2})")
SURROGATE = re.compile(r"[\ud800-\udfff]")
JSON_MEDIA_TYPE = re.compile(r"` + jsonMediaTypePattern + `", re.ASCII | re.IGNORECASE)
MAX_JSON_BYTES = 64 * 1024


def valid_text(kind, value):
    if kind == "Boolean":
        return value in ("true", "false")
    if kind == "Integer":
        return NUMBER_SYNTAX.fullmatch(value) and not any(c in value for c in ".eE")
    if kind == "Real":
        return NUMBER_SYNTAX.fullmatch(value) is not None
    return kind == "String"


def valid_query(raw, fields):
    if not raw.isascii() or ";" in raw or INVALID_ESCAPE.search(raw):
        return False
    try:
        pairs = parse_qsl(raw, keep_blank_values=True, strict_parsing=True, errors="strict")
    except ValueError:
        return False
    seen = set()
    for name, value in pairs:
        if name in seen or name not in fields or not valid_text(fields[name][0], value):
            return False
        seen.add(name)
    return all(not required or name in seen for name, (_, required) in fields.items())


class Number(str):
    """Keep JSON number spelling without host floating-point conversion."""


def integral_number(value):
    mantissa, _, exponent = value.lower().removeprefix("-").partition("e")
    whole, _, fraction = mantissa.partition(".")
    digits = whole + fraction
    significant = digits.rstrip("0")
    if not significant:
        return True
    needed_exponent = len(fraction) - (len(digits) - len(significant))
    count = exponent.lstrip("+-").lstrip("0")
    power = 100000 if len(count) > 5 else int(count or "0")
    if exponent.startswith("-"):
        power = -power
    return power >= needed_exponent


def valid_value(kind, value):
    if kind == "Integer":
        return type(value) is Number and integral_number(value)
    if kind == "Real":
        return type(value) is Number
    if kind == "Boolean":
        return type(value) is bool
    return kind == "String" and type(value) is str and not SURROGATE.search(value)


def reject_non_json_number(_):
    raise ValueError("non-JSON number")


def json_object(pairs):
    values = {}
    for name, value in pairs:
        if SURROGATE.search(name):
            raise ValueError("unpaired surrogate in JSON field name")
        if name in values:
            raise ValueError("duplicate JSON field")
        values[name] = value
    return values


def valid_json(data, fields):
    try:
        values = json.loads(
            data.decode("utf-8"), parse_int=Number, parse_float=Number,
            parse_constant=reject_non_json_number, object_pairs_hook=json_object,
        )
    except (ValueError, RecursionError):
        return False
    if type(values) is not dict:
        return False
    return (
        all(name in fields and valid_value(fields[name][0], value) for name, value in values.items())
        and all(not required or name in values for name, (_, required) in fields.items())
    )


class Handler(BaseHTTPRequestHandler):
    timeout = 10

    def do_GET(self):
        # Use the original request target, including any leading slashes.
        path, _, query = self.requestline.split()[1].partition("?")
        methods = ROUTES.get(path)
        if methods is None:
            self.send_status(404)
            return
        operation = methods.get(self.command)
        if operation is None:
            self.send_response(405)
            self.send_header("Allow", ", ".join(sorted(methods)))
            self.end_headers()
            return
        binding, status, body, fields = operation
        if binding == "query" and not valid_query(query, fields):
            self.send_status(400)
            return
        if binding == "json":
            error = self.check_json(fields)
            if error:
                self.send_status(error)
                return
        if status == 204:
            self.send_status(status)
            return
        payload = body.encode("ascii")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    do_HEAD = do_POST = do_PUT = do_PATCH = do_DELETE = do_OPTIONS = do_GET

    def send_status(self, status):
        self.send_response(status)
        self.end_headers()

    def check_json(self, fields):
        types = self.headers.get_all("Content-Type", [])
        if len(types) != 1 or not JSON_MEDIA_TYPE.fullmatch(types[0]):
            return 415
        lengths = self.headers.get_all("Content-Length", [])
        if len(lengths) != 1 or self.headers.get("Transfer-Encoding") is not None:
            return 400
        declared = lengths[0].strip()
        if not declared.isascii() or not declared.isdecimal():
            return 400
        digits = declared.lstrip("0")
        if len(digits) > 5:
            return 413
        length = int(digits or "0")
        if length > MAX_JSON_BYTES:
            return 413
        if length == 0:
            return 400
        data = self.rfile.read(length)
        if len(data) != length or not valid_json(data, fields):
            return 400
        return 0


def main():
    listen = os.getenv("SKYVIEW_AAC_LISTEN") or "127.0.0.1:8080"
    host, _, port_text = listen.partition(":")
    try:
        address = IPv4Address(host)
        if not (1 <= len(port_text) <= 5 and port_text.isascii() and port_text.isdecimal()):
            raise ValueError()
        port = int(port_text)
        if str(address) != host or str(port) != port_text or not 1 <= port <= 65535:
            raise ValueError()
    except ValueError:
        raise SystemExit("SKYVIEW_AAC_LISTEN must be a literal IPv4 address and port")
    with HTTPServer((host, port), Handler) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
`

const cSharpHTTPProject = `<Project Sdk="Microsoft.NET.Sdk.Web">
  <PropertyGroup>
    <TargetFramework>net10.0</TargetFramework>
    <ImplicitUsings>enable</ImplicitUsings>
    <Nullable>enable</Nullable>
  </PropertyGroup>
</Project>
`

const cSharpHTTPStart = `// Generated by SkyView. This server returns placeholder responses.
using System.Globalization;
using System.Net;
using System.Net.Sockets;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Http.Features;

var routes = new Dictionary<string, Dictionary<string, Operation>>(StringComparer.Ordinal)
{
`

const cSharpHTTPEnd = `};

string? listen = Environment.GetEnvironmentVariable("SKYVIEW_AAC_LISTEN");
if (string.IsNullOrEmpty(listen))
{
    listen = "127.0.0.1:8080";
}

var parts = listen.Split(':');
if (parts.Length != 2 || !IPAddress.TryParse(parts[0], out var address) ||
    address.AddressFamily != AddressFamily.InterNetwork || address.ToString() != parts[0] ||
    !int.TryParse(parts[1], NumberStyles.None, CultureInfo.InvariantCulture, out var port) ||
    port < 1 || port > 65535 || port.ToString(CultureInfo.InvariantCulture) != parts[1])
{
    throw new InvalidOperationException("SKYVIEW_AAC_LISTEN must be a literal IPv4 address and port");
}

var builder = WebApplication.CreateSlimBuilder(Array.Empty<string>());
builder.Configuration.Sources.Clear();
builder.WebHost.ConfigureKestrel(server => server.Listen(address, port));
var app = builder.Build();
app.Run(async context =>
{
    string rawTarget = context.Features.Get<IHttpRequestFeature>()?.RawTarget ?? "";
    string[] target = rawTarget.Split('?', 2);
    if (!routes.TryGetValue(target[0], out var methods))
    {
        context.Response.StatusCode = StatusCodes.Status404NotFound;
        return;
    }

    if (!methods.TryGetValue(context.Request.Method, out var selected))
    {
        context.Response.Headers["Allow"] = string.Join(", ", methods.Keys.Order(StringComparer.Ordinal));
        context.Response.StatusCode = StatusCodes.Status405MethodNotAllowed;
        return;
    }

    int error = selected.Binding switch
    {
        "query" when !RequestCheck.ValidQuery(target.Length == 2 ? target[1] : "", selected.Fields)
            => StatusCodes.Status400BadRequest,
        "json" => await RequestCheck.CheckJson(context.Request, selected.Fields),
        _ => 0,
    };
    if (error != 0)
    {
        context.Response.StatusCode = error;
        return;
    }

    context.Response.StatusCode = selected.Status;
    if (selected.Status == StatusCodes.Status204NoContent)
    {
        return;
    }

    context.Response.ContentType = "application/json";
    await context.Response.WriteAsync(selected.Body);
});
app.Run();

record Field(string Kind, bool Required);
record Operation(string Binding, int Status, string Body, Dictionary<string, Field> Fields);

static class RequestCheck
{
    const int MaxJsonBytes = 64 * 1024;
    static readonly UTF8Encoding StrictUtf8 = new(false, true);
    static readonly Regex JsonMediaType = new(
        @"\A` + jsonMediaTypePattern + `\z",
        RegexOptions.IgnoreCase | RegexOptions.NonBacktracking | RegexOptions.CultureInvariant);
    static readonly Regex NumberSyntax = new(
        @"\A-?(0|[1-9][0-9]*)([.][0-9]+)?([eE][+-]?[0-9]+)?\z",
        RegexOptions.NonBacktracking | RegexOptions.CultureInvariant);

    public static bool ValidQuery(string raw, IReadOnlyDictionary<string, Field> fields)
    {
        var seen = new HashSet<string>(StringComparer.Ordinal);
        if (raw.Length != 0)
        {
            if (raw.Contains(';') || raw.Any(c => c >= 128))
            {
                return false;
            }
            foreach (string pair in raw.Split('&'))
            {
                int equals = pair.IndexOf('=');
                if (equals < 0 ||
                    !DecodeQueryPart(pair.AsSpan(0, equals), out string name) ||
                    !DecodeQueryPart(pair.AsSpan(equals + 1), out string value) ||
                    !fields.TryGetValue(name, out var spec) || !seen.Add(name) ||
                    !ValidText(spec.Kind, value))
                {
                    return false;
                }
            }
        }
        return fields.All(field => !field.Value.Required || seen.Contains(field.Key));
    }

    static bool DecodeQueryPart(ReadOnlySpan<char> text, out string value)
    {
        value = "";
        var data = new byte[text.Length];
        int length = 0;
        for (int i = 0; i < text.Length; i++)
        {
            if (text[i] != '%')
            {
                data[length++] = (byte)(text[i] == '+' ? ' ' : text[i]);
                continue;
            }
            if (i + 2 >= text.Length || !Uri.IsHexDigit(text[i + 1]) || !Uri.IsHexDigit(text[i + 2]) ||
                !byte.TryParse(text.Slice(i + 1, 2), NumberStyles.HexNumber, CultureInfo.InvariantCulture, out byte decoded))
            {
                return false;
            }
            data[length++] = decoded;
            i += 2;
        }
        try
        {
            value = StrictUtf8.GetString(data, 0, length);
            return true;
        }
        catch (DecoderFallbackException)
        {
            return false;
        }
    }

    static bool ValidText(string kind, string value) => kind switch
    {
        "Boolean" => value is "true" or "false",
        "Integer" => NumberSyntax.IsMatch(value) && value.IndexOfAny(['.', 'e', 'E']) < 0,
        "Real" => NumberSyntax.IsMatch(value),
        "String" => true,
        _ => false,
    };

    public static async Task<int> CheckJson(HttpRequest request, IReadOnlyDictionary<string, Field> fields)
    {
        var types = request.Headers["Content-Type"];
        if (types.Count != 1 || types[0] is not string mediaType ||
            mediaType.Any(c => c > 127) || !JsonMediaType.IsMatch(mediaType))
        {
            return StatusCodes.Status415UnsupportedMediaType;
        }
        if (request.ContentLength > MaxJsonBytes)
        {
            return StatusCodes.Status413PayloadTooLarge;
        }
        if (request.ContentLength is not long length || length <= 0 ||
            request.Headers.ContainsKey("Transfer-Encoding"))
        {
            return StatusCodes.Status400BadRequest;
        }

        var data = new byte[(int)length];
        try
        {
            await request.Body.ReadExactlyAsync(data, request.HttpContext.RequestAborted);
            StrictUtf8.GetCharCount(data);
            using var document = JsonDocument.Parse(data, new JsonDocumentOptions { MaxDepth = 16 });
            if (ValidObject(document.RootElement, fields))
            {
                return 0;
            }
        }
        catch (Exception error) when (error is JsonException or IOException or DecoderFallbackException)
        {
            return StatusCodes.Status400BadRequest;
        }
        return StatusCodes.Status400BadRequest;
    }

    static bool ValidObject(JsonElement value, IReadOnlyDictionary<string, Field> fields)
    {
        if (value.ValueKind != JsonValueKind.Object)
        {
            return false;
        }
        var seen = new HashSet<string>(StringComparer.Ordinal);
        foreach (var property in value.EnumerateObject())
        {
            string name;
            try
            {
                name = property.Name;
            }
            catch (InvalidOperationException)
            {
                return false;
            }
            if (!fields.TryGetValue(name, out var spec) || !seen.Add(name) ||
                !ValidValue(spec.Kind, property.Value))
            {
                return false;
            }
        }
        return fields.All(field => !field.Value.Required || seen.Contains(field.Key));
    }

    static bool ValidValue(string kind, JsonElement value) => kind switch
    {
        "Boolean" => value.ValueKind is JsonValueKind.True or JsonValueKind.False,
        "Integer" => value.ValueKind == JsonValueKind.Number && IntegralNumber(value.GetRawText()),
        "Real" => value.ValueKind == JsonValueKind.Number,
        "String" => value.ValueKind == JsonValueKind.String && ValidString(value),
        _ => false,
    };

    static bool ValidString(JsonElement value)
    {
        try
        {
            return value.GetString() is not null;
        }
        catch (InvalidOperationException)
        {
            return false;
        }
    }

    static bool IntegralNumber(string value)
    {
        string[] number = value.TrimStart('-').ToLowerInvariant().Split('e', 2);
        string[] mantissa = number[0].Split('.', 2);
        string fraction = mantissa.Length == 2 ? mantissa[1] : "";
        string digits = mantissa[0] + fraction;
        string significant = digits.TrimEnd('0');
        if (significant.Length == 0)
        {
            return true;
        }
        int neededExponent = fraction.Length - (digits.Length - significant.Length);
        if (number.Length == 1)
        {
            return neededExponent <= 0;
        }
        string count = number[1].TrimStart('+', '-').TrimStart('0');
        int power = count.Length > 5 ? 100000 :
            count.Length == 0 ? 0 : int.Parse(count, CultureInfo.InvariantCulture);
        if (number[1].StartsWith('-'))
        {
            power = -power;
        }
        return power >= neededExponent;
    }
}
`
