package architecture

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestArchitectureTracePaths(t *testing.T) {
	readme, err := content.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`\]\(([^)]+)\)`).FindAllSubmatch(readme, -1)
	for _, match := range links {
		target := string(match[1])
		if strings.Contains(target, "://") {
			continue
		}
		filename, _, _ := strings.Cut(target, "#")
		if filename != "" {
			if _, err := os.Stat(filename); err != nil {
				t.Errorf("architecture guide link %q: %v", target, err)
			}
		}
	}
}
