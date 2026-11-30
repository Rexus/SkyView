package standards

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestCalculationArgumentsRejectNonScalarValues(t *testing.T) {
	for _, raw := range []string{`"1+2"`, `null`, `[1]`, `1e999`} {
		_, err := (CalculationRequest{Name: "Demo::Scale", Arguments: []json.RawMessage{json.RawMessage(raw)}}).Validate()
		if err == nil {
			t.Errorf("accepted non-scalar argument %s", raw)
		}
	}
}

func TestNativeCalculation(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	file := "Dynamics.sysml"
	files := map[string]string{file: `package Dynamics {
        private import ScalarValues::*;
        private import TrigFunctions::cos;
        calc def Scale {
            in factor : Real;
            in angle : Real;
            return : Real = factor * cos(angle);
        }
        calc def Capture { in angle : Real; return : Boolean = angle < 0.5; }
    }`}
	native := NewRunner(DefaultHome(), "java")
	result, err := native.Evaluate(context.Background(), files, file, CalculationRequest{
		Name: "Dynamics::Scale", Arguments: []json.RawMessage{json.RawMessage("-2.5"), json.RawMessage("0.4")},
	})
	if err != nil || result.Error != "" {
		t.Fatalf("valid calculation failed: %+v (%v)", result, err)
	}
	var value float64
	if err := json.Unmarshal(result.Value, &value); err != nil || math.Abs(value+2.5*math.Cos(0.4)) > 1e-10 {
		t.Fatalf("unexpected value %s (%v)", result.Value, err)
	}
	result, err = native.Evaluate(context.Background(), files, file, CalculationRequest{
		Name: "Dynamics::Capture", Arguments: []json.RawMessage{json.RawMessage("0.8")},
	})
	if err != nil || result.Error != "" || string(result.Value) != "false" {
		t.Fatalf("expected a false result: %+v (%v)", result, err)
	}
}
