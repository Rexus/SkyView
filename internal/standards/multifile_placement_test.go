package standards

import (
	"context"
	"os"
	"testing"
)

func TestNativeMultiFilePlacement(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("set SKYVIEW_NATIVE_TESTS=1 with the pinned checker installed")
	}
	files, err := Collect("../sysml/testdata/saved-view-placement")
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(DefaultHome(), os.Getenv("SKYVIEW_SYSML_JAVA"))
	result, err := runner.Check(context.Background(), files)
	if err != nil || result.Status != "passed" || len(result.Diagnostics) > 0 {
		t.Fatalf("native placement fixture: %s (%v): %+v", result.Status, err, result.Diagnostics)
	}
}
