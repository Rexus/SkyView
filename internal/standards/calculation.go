package standards

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

var calculationName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(::[A-Za-z_][A-Za-z0-9_]*)*$`)

type CalculationRequest struct {
	Name      string            `json:"name"`
	Arguments []json.RawMessage `json:"arguments"`
}

func (request CalculationRequest) Validate() ([]any, error) {
	if len(request.Name) > 512 || !calculationName.MatchString(request.Name) || len(request.Arguments) > 32 {
		return nil, fmt.Errorf("select a calculation with a simple qualified name and at most 32 arguments")
	}
	args := make([]any, 0, len(request.Arguments))
	for _, argument := range request.Arguments {
		literal := string(argument)
		if literal == "true" || literal == "false" {
			args = append(args, literal == "true")
			continue
		}
		value, err := strconv.ParseFloat(literal, 64)
		if len(literal) > 64 || err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, fmt.Errorf("arguments must be finite numbers or Booleans")
		}
		args = append(args, value)
	}
	return args, nil
}

type CalculationResult struct {
	Value json.RawMessage `json:"value,omitempty"`
	Error string          `json:"evaluationError,omitempty"`
}

func (r *Runner) Evaluate(ctx context.Context, files map[string]string, file string, request CalculationRequest) (CalculationResult, error) {
	if err := ValidateSnapshot(files); err != nil {
		return CalculationResult{}, err
	}
	if _, ok := files[file]; !ok {
		return CalculationResult{}, fmt.Errorf("calculation file is outside the snapshot")
	}
	args, err := request.Validate()
	if err != nil {
		return CalculationResult{}, err
	}
	response, err := r.runPilot(ctx, map[string]any{"files": files, "calculation": map[string]any{
		"file": file, "name": request.Name, "arguments": args,
	}})
	if err != nil {
		return CalculationResult{}, err
	}
	var result CalculationResult
	if err := json.Unmarshal(response, &result); err != nil || (len(result.Value) == 0 && result.Error == "") {
		return CalculationResult{}, fmt.Errorf("incomplete native calculation result")
	}
	return result, nil
}
