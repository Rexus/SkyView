package repository

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestGenerateFunctionLibraryMatchesContract(t *testing.T) {
	functions := []FunctionContract{
		{Endpoint: "Read_Total", ResponseType: "Integer"},
		{Endpoint: "read_name", ResponseType: "String"},
		{Endpoint: "is_ready", ResponseType: "Boolean"},
		{Endpoint: "read_price", ResponseType: "Real"},
	}
	reversed := slices.Clone(functions)
	slices.Reverse(reversed)
	for _, tt := range []struct {
		language string
		source   string
		header   string
		paths    []string
	}{
		{language: "c", source: "functions.c", header: "functions.h", paths: []string{"functions.c", "functions.h", "functions.json"}},
		{language: "cpp", source: "functions.cpp", header: "functions.hpp", paths: []string{"functions.cpp", "functions.hpp", "functions.json"}},
		{language: "rust", source: "lib.rs", paths: []string{"functions.json", "lib.rs"}},
	} {
		t.Run(tt.language, func(t *testing.T) {
			files, err := GenerateFunctionLibrary("counter", tt.language, functions)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, tt.paths) {
				t.Fatalf("generated paths = %v, want %v", got, tt.paths)
			}
			again, err := GenerateFunctionLibrary("counter", tt.language, reversed)
			if err != nil || !maps.EqualFunc(files, again, bytes.Equal) {
				t.Fatalf("endpoint reordering changed generated files: %v", err)
			}
			checkFunctionInterface(t, files["functions.json"], tt.language)
			source := string(files[tt.source])
			header := string(files[tt.header])
			for _, value := range []struct {
				symbol, placeholder, cType, cppType, rustType string
			}{
				{"skyview_counter_is_ready", "true", "bool", "bool", "bool"},
				{"skyview_counter_read_name", `""`, "const char*", "std::string_view", "&'static str"},
				{"skyview_counter_read_price", "0.0", "double", "double", "f64"},
				{"skyview_counter_read_total", "0", "int64_t", "std::int64_t", "i64"},
			} {
				if tt.language == "rust" {
					declaration := "pub fn " + value.symbol + "() -> " + value.rustType
					if !strings.Contains(source, declaration+" {\n    "+value.placeholder+"\n}") {
						t.Errorf("%s lacks typed Rust placeholder %s", tt.source, value.symbol)
					}
					continue
				}
				returnType, parameters := value.cType, "void"
				if tt.language == "cpp" {
					returnType, parameters = value.cppType, ""
				}
				declaration := returnType + " " + value.symbol + "(" + parameters + ")"
				if !strings.Contains(header, declaration+";") ||
					!strings.Contains(source, declaration+" {\n    return "+value.placeholder+";\n}") {
					t.Errorf("%s lacks matching declaration and typed placeholder for %s", tt.source, value.symbol)
				}
			}
		})
	}
}

func checkFunctionInterface(t *testing.T, data []byte, language string) {
	t.Helper()
	var document struct {
		Version   int
		Protocol  string
		Module    string
		Language  string
		Functions []struct{ Endpoint, Symbol, ResponseType string }
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse generated function interface: %v", err)
	}
	if document.Version != 1 || document.Protocol != "inProcess" || document.Module != "counter" || document.Language != language {
		t.Fatalf("unexpected generated function interface: %s", data)
	}
	expected := []struct{ Endpoint, Symbol, ResponseType string }{
		{"is_ready", "skyview_counter_is_ready", "Boolean"},
		{"read_name", "skyview_counter_read_name", "String"},
		{"read_price", "skyview_counter_read_price", "Real"},
		{"Read_Total", "skyview_counter_read_total", "Integer"},
	}
	if !slices.Equal(document.Functions, expected) {
		t.Errorf("generated functions = %v, want %v", document.Functions, expected)
	}
}

func TestGenerateFunctionLibraryRefusesInvalidContracts(t *testing.T) {
	valid := FunctionContract{Endpoint: "count", ResponseType: "Integer"}
	for _, tt := range []struct {
		name, module, language string
		functions              []FunctionContract
	}{
		{"invalid directory", "../counter", "c", []FunctionContract{valid}},
		{"reserved directory", "nul", "c", []FunctionContract{valid}},
		{"unsupported language", "counter", "python", []FunctionContract{valid}},
		{"empty contract", "counter", "rust", nil},
		{"unsupported response", "counter", "c", []FunctionContract{{Endpoint: "count", ResponseType: "Item"}}},
		{"case collision", "counter", "cpp", []FunctionContract{valid, {Endpoint: "COUNT", ResponseType: "Integer"}}},
		{"reserved identifier shape", "counter", "cpp", []FunctionContract{{Endpoint: "read__count", ResponseType: "Integer"}}},
		{"identifier injection", "counter", "rust", []FunctionContract{{Endpoint: "count\n()", ResponseType: "Integer"}}},
		{"overlong identifier", "counter", "c", []FunctionContract{{Endpoint: strings.Repeat("x", 81), ResponseType: "Integer"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if files, err := GenerateFunctionLibrary(tt.module, tt.language, tt.functions); err == nil || files != nil {
				t.Fatalf("invalid contract generated %v, error %v", files, err)
			}
		})
	}
}

func TestGenerateFunctionLibraryQualifiesSymbolsByModule(t *testing.T) {
	seen := map[string]bool{}
	for _, tt := range []struct{ module, endpoint string }{
		{"motion-limits", "apply"}, {"motion_limits", "apply"}, {"motion", "limits_apply"},
		{"motionz0limits", "apply"},
	} {
		files, err := GenerateFunctionLibrary(tt.module, "c", []FunctionContract{
			{Endpoint: tt.endpoint, ResponseType: "Real"},
		})
		if err != nil {
			t.Fatal(err)
		}
		var document struct{ Functions []struct{ Symbol string } }
		if err := json.Unmarshal(files["functions.json"], &document); err != nil || len(document.Functions) != 1 {
			t.Fatalf("unexpected interface for %s/%s: %v", tt.module, tt.endpoint, err)
		}
		symbol := document.Functions[0].Symbol
		if strings.Contains(symbol, "__") || seen[symbol] {
			t.Errorf("ambiguous or reserved symbol %q for %s/%s", symbol, tt.module, tt.endpoint)
		}
		seen[symbol] = true
	}
}
