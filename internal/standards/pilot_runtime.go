package standards

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const publishedPilotJarSHA256 = "7d6f1f2d555ddde2538a2b4f726709ba261567aa6c7eb172ad7db762d01efbaf"
const publishedPilotRuntimeSHA256 = "2e09b13aec0a5c0d5e32f241bf7633edbe40a526f54add7ee369964ced4e8abb"

// These Maven Central artifacts replace the matching bundled dependencies of
// the 2026-04 pilot. The pilot and standard-library classes come from upstream.
type pilotDependency struct {
	group, artifact, version, digest, namespace string
}

var pilotDependencies = []pilotDependency{
	{"com.google.code.gson", "gson", "2.13.2", "dd0ce1b55a3ed2080cb70f9c655850cda86c206862310009dcb5e5c95265a5e0", "com/google/gson/"},
	{"com.squareup.okhttp3", "okhttp", "4.12.0", "b1050081b14bb7a3a7e55a4d3ef01b5dcfabc453b4573a4fc019767191d5f4e0", "okhttp3/"},
	{"com.squareup.okhttp3", "logging-interceptor", "4.12.0", "f3e8d5f0903c250c2b55d2f47fcfe008e80634385da8385161c7a63aaed0c74c", "okhttp3/logging/"},
	{"com.squareup.okio", "okio-jvm", "3.6.0", "67543f0736fc422ae927ed0e504b98bc5e269fda0d3500579337cb713da28412", "okio/"},
	{"org.jetbrains.kotlin", "kotlin-stdlib", "1.9.10", "55e989c512b80907799f854309f3bc7782c5b3d13932442d0379d5c472711504", "kotlin/"},
}

func pilotRuntimeHash(r Release) string {
	if r.JarSHA256 == publishedPilotJarSHA256 {
		return publishedPilotRuntimeSHA256
	}
	return r.JarSHA256
}

func (d pilotDependency) jarName() string {
	return d.artifact + "-" + d.version + ".jar"
}

func (d pilotDependency) mavenPath() string {
	return "META-INF/maven/" + d.group + "/" + d.artifact + "/"
}

func (d pilotDependency) cachedJar(ctx context.Context, cache string, log io.Writer) (string, error) {
	target := filepath.Join(cache, d.jarName())
	if _, err := os.Stat(target); os.IsNotExist(err) {
		fmt.Fprintf(log, "Downloading pinned pilot runtime dependency %s\n", d.jarName())
		url := "https://repo.maven.apache.org/maven2/" + strings.ReplaceAll(d.group, ".", "/") +
			"/" + d.artifact + "/" + d.version + "/" + d.jarName()
		if err := download(ctx, url, target); err != nil {
			return "", err
		}
	}
	return target, checkHash(target, d.digest)
}

func preparePilotRuntime(ctx context.Context, r Release, kernel, cache string, log io.Writer) error {
	if err := checkHash(kernel, r.JarSHA256); err != nil {
		return err
	}
	if pilotRuntimeHash(r) == r.JarSHA256 {
		return nil
	}
	cache = filepath.Join(cache, "runtime")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	var jars []string
	for _, dep := range pilotDependencies {
		path, err := dep.cachedJar(ctx, cache, log)
		if err != nil {
			return fmt.Errorf("pilot runtime dependency %s: %w", dep.artifact, err)
		}
		jars = append(jars, path)
	}
	temp, err := os.CreateTemp(filepath.Dir(kernel), ".pilot-runtime-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	err = writePilotRuntime(temp, kernel, jars)
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := checkHash(temp.Name(), pilotRuntimeHash(r)); err != nil {
		return fmt.Errorf("assembled pilot runtime: %w", err)
	}
	if err := os.Chmod(temp.Name(), 0644); err != nil {
		return err
	}
	return os.Rename(temp.Name(), kernel)
}

func pilotClassPath(name string) string {
	if versioned, ok := strings.CutPrefix(name, "META-INF/versions/"); ok {
		_, path, _ := strings.Cut(versioned, "/")
		return path
	}
	return name
}

func replacedPilotEntry(name string) bool {
	for _, prefix := range []string{
		"com/google/gson/", "okhttp3/", "okio/",
		"META-INF/maven/com.google.code.gson/gson/",
		"META-INF/maven/com.squareup.okhttp3/okhttp/",
		"META-INF/maven/com.squareup.okhttp3/logging-interceptor/",
		"META-INF/maven/com.squareup.okio/okio/",
	} {
		if strings.HasPrefix(pilotClassPath(name), prefix) {
			return true
		}
	}
	return false
}

func writePilotRuntime(out io.Writer, original string, replacementJars []string) error {
	if len(replacementJars) != len(pilotDependencies) {
		return fmt.Errorf("incomplete replacement dependencies")
	}
	upstream, err := zip.OpenReader(original)
	if err != nil {
		return err
	}
	defer upstream.Close()
	archive := zip.NewWriter(out)
	names := map[string]bool{}
	for _, f := range upstream.File {
		if !replacedPilotEntry(f.Name) {
			var err error
			if f.FileInfo().IsDir() {
				header := f.FileHeader
				_, err = archive.CreateHeader(&header)
			} else {
				err = archive.Copy(f)
			}
			if err != nil {
				return err
			}
			names[f.Name] = true
		}
	}
	for i, path := range replacementJars {
		if err := copyPilotDependency(archive, names, pilotDependencies[i], path); err != nil {
			return err
		}
	}
	return archive.Close()
}

func copyPilotDependency(archive *zip.Writer, names map[string]bool, dep pilotDependency, path string) error {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer reader.Close()
	classes := 0
	for _, f := range reader.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		switch {
		case strings.HasPrefix(pilotClassPath(name), dep.namespace):
			classes++
		case strings.HasPrefix(name, "META-INF/") && strings.HasSuffix(name, ".kotlin_module"):
		case strings.HasPrefix(name, dep.mavenPath()) && name != dep.mavenPath()+"pom.properties":
		case name == "META-INF/LICENSE" || name == "META-INF/LICENSE.txt" ||
			name == "META-INF/NOTICE" || name == "META-INF/NOTICE.txt":
			name = "META-INF/skyview-dependencies/" + dep.artifact + "/" + strings.TrimPrefix(name, "META-INF/")
		default:
			continue
		}
		if names[name] {
			return fmt.Errorf("overlapping pilot runtime entry %s", name)
		}
		names[name] = true
		entry := *f
		entry.Name = name
		if err := archive.Copy(&entry); err != nil {
			return err
		}
	}
	if classes == 0 {
		return fmt.Errorf("pilot runtime dependency %s has no payload", dep.artifact)
	}
	// Shaded Maven metadata keeps each replacement visible to inventory tools.
	properties, err := archive.CreateHeader(&zip.FileHeader{Name: dep.mavenPath() + "pom.properties", Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(properties, "groupId=%s\nartifactId=%s\nversion=%s\n", dep.group, dep.artifact, dep.version)
	return err
}
