package standards

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPilotRuntimeReplacesDependenciesAndKeepsPilotResources(t *testing.T) {
	dir := t.TempDir()
	makeJar := func(name string, entries map[string]string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		jar := zip.NewWriter(file)
		for path, content := range entries {
			w, err := jar.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, content); err != nil {
				t.Fatal(err)
			}
		}
		if err := jar.Close(); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}

	original := makeJar("kernel.jar", map[string]string{
		"org/omg/sysml/Pilot.class":                                 "official pilot",
		"META-INF/LICENSE":                                          "upstream notices",
		"com/google/gson/Removed.class":                             "old Gson",
		"META-INF/versions/11/com/google/gson/Removed.class":        "old versioned Gson",
		"okhttp3/Old.class":                                         "old OkHttp",
		"META-INF/maven/com.squareup.okhttp3/okhttp/pom.properties": "version=3.14.7",
		"okio/Old.class":                                            "old Okio",
	})
	upstreamHash, err := fileHash(original)
	if err != nil {
		t.Fatal(err)
	}
	var jars []string
	for _, dependency := range pilotDependencies {
		jars = append(jars, makeJar(dependency.jarName(), map[string]string{
			dependency.namespace + dependency.artifact + ".class": dependency.version,
			"META-INF/LICENSE": "dependency license",
		}))
	}
	var output bytes.Buffer
	if err := writePilotRuntime(&output, original, jars); err != nil {
		t.Fatal(err)
	}
	if err := checkHash(original, upstreamHash); err != nil {
		t.Fatal("assembly modified the source archive", err)
	}
	runtime, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]string)
	for _, f := range runtime.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name] = string(content)
	}
	for _, name := range []string{
		"com/google/gson/Removed.class", "META-INF/versions/11/com/google/gson/Removed.class",
		"okhttp3/Old.class", "okio/Old.class",
	} {
		if _, ok := entries[name]; ok {
			t.Errorf("obsolete dependency entry survived: %s", name)
		}
	}
	if entries["org/omg/sysml/Pilot.class"] != "official pilot" ||
		entries["META-INF/LICENSE"] != "upstream notices" {
		t.Fatal("upstream implementation or license did not survive assembly")
	}
	for _, dependency := range pilotDependencies {
		properties := "groupId=" + dependency.group + "\nartifactId=" + dependency.artifact + "\nversion=" + dependency.version + "\n"
		if entries[dependency.mavenPath()+"pom.properties"] != properties ||
			entries[dependency.namespace+dependency.artifact+".class"] != dependency.version ||
			entries["META-INF/skyview-dependencies/"+dependency.artifact+"/LICENSE"] != "dependency license" {
			t.Errorf("missing verified payload, Maven identity or license for %s", dependency.artifact)
		}
	}
}
