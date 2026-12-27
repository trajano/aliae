package validate

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

type schemaIssue struct {
	message string
	path    []string
}

type schemaValidator interface {
	Validate(schema []byte, document any) ([]schemaIssue, error)
}

type jsonSchemaValidator struct{}

func (jsonSchemaValidator) Validate(schema []byte, document any) ([]schemaIssue, error) {
	const schemaURL = "https://aliae.dev/schema.json"
	resource, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		return nil, err
	}

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	if err := compiler.AddResource(schemaURL, resource); err != nil {
		return nil, err
	}
	compiled, err := compiler.Compile(schemaURL)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	err = compiled.Validate(instance)
	if err == nil {
		return nil, nil
	}

	validationError, ok := errors.AsType[*jsonschema.ValidationError](err)
	if !ok {
		return nil, err
	}
	return collectIssues(nil, validationError, message.NewPrinter(language.English)), nil
}

func collectIssues(issues []schemaIssue, validationError *jsonschema.ValidationError, printer *message.Printer) []schemaIssue {
	if len(validationError.Causes) > 0 {
		for _, cause := range validationError.Causes {
			issues = collectIssues(issues, cause, printer)
		}
		return issues
	}

	prefix := strings.Join(validationError.InstanceLocation, ".")
	if prefix == "" {
		prefix = "(root)"
	}
	prefix += ": "

	if required, ok := validationError.ErrorKind.(*kind.Required); ok {
		for _, property := range required.Missing {
			issues = append(issues, schemaIssue{
				message: prefix + property + " is required",
				path:    validationError.InstanceLocation,
			})
		}
		return issues
	}

	return append(issues, schemaIssue{
		message: prefix + validationError.ErrorKind.LocalizedString(printer),
		path:    validationError.InstanceLocation,
	})
}
