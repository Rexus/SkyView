package repository

import (
	"fmt"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
)

func nativeHTTPRoute(binding, operation Mapping) (HTTPRoute, error) {
	subject := binding.Subject.QualifiedName
	properties := operation.Properties
	method, ok := strings.CutPrefix(properties["method"].Value, realizationFamily+"HTTP::Method::")
	if !ok {
		return HTTPRoute{}, fmt.Errorf("%s needs one explicit HTTP method", subject)
	}
	route := HTTPRoute{
		OperationID: properties["operationId"].Value, Path: binding.Properties["endpoint"].Value, Method: method,
	}
	if mode, specified := properties["requestBinding"]; specified {
		if route.RequestBinding, ok = strings.CutPrefix(mode.Value, realizationFamily+"HTTP::RequestBinding::"); !ok {
			return HTTPRoute{}, fmt.Errorf("%s needs a supported HTTP request binding", subject)
		}
	}
	if status, specified := properties["successStatus"]; specified {
		value, ok := strings.CutPrefix(status.Value, realizationFamily+"HTTP::SuccessStatus::")
		if ok {
			route.SuccessStatus = map[string]int{"ok": 200, "created": 201, "noContent": 204}[value]
		}
		if route.SuccessStatus == 0 {
			return HTTPRoute{}, fmt.Errorf("%s needs a supported HTTP success status", subject)
		}
	}
	for _, payload := range binding.Subject.Payload {
		switch payload.Direction {
		case "in":
			if route.RequestFields != nil || len(payload.Fields) == 0 {
				return HTTPRoute{}, fmt.Errorf("%s needs at most one record input", subject)
			}
			route.RequestFields = httpFields(payload.Fields)
		case "out":
			if route.ResponseType != "" || route.ResponseFields != nil {
				return HTTPRoute{}, fmt.Errorf("%s needs at most one HTTP response payload", subject)
			}
			if scalar, ok := strings.CutPrefix(payload.Type, "ScalarValues::"); ok {
				route.ResponseType = scalar
			} else if len(payload.Fields) != 0 {
				route.ResponseFields = httpFields(payload.Fields)
			} else {
				return HTTPRoute{}, fmt.Errorf("%s uses an unsupported HTTP response type %s", subject, payload.Type)
			}
		default:
			return HTTPRoute{}, fmt.Errorf("%s has an unsupported HTTP payload direction %q", subject, payload.Direction)
		}
	}
	if (len(route.RequestFields) != 0 || len(route.ResponseFields) != 0) && route.SuccessStatus == 0 {
		return HTTPRoute{}, fmt.Errorf("%s needs an explicit HTTP success status for a record operation", subject)
	}
	return route, nil
}

func httpFields(fields []standards.NativeRealizationField) []HTTPField {
	result := make([]HTTPField, len(fields))
	for i, field := range fields {
		result[i] = HTTPField{Name: field.Name, Type: strings.TrimPrefix(field.Type, "ScalarValues::"), Required: field.Required}
	}
	return result
}
