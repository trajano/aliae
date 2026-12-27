package validate

import (
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	yamlv3 "go.yaml.in/yaml/v3"
)

type LineResolver struct {
	root  *yamlv3.Node
	lines []string
}

func NewLineResolver(data []byte) (*LineResolver, error) {
	var root yamlv3.Node
	if err := yamlv3.Unmarshal(data, &root); err != nil {
		return nil, err
	}

	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	return &LineResolver{
		root:  &root,
		lines: strings.Split(text, "\n"),
	}, nil
}

func (r *LineResolver) Annotate(path, message string) string {
	if path == "" {
		return r.annotate(slices.Values([]string(nil)), message)
	}
	return r.annotate(strings.SplitSeq(path, "."), message)
}

func (r *LineResolver) annotate(path iter.Seq[string], message string) string {
	if r == nil {
		return message
	}

	node := findYAMLNode(r.root, path)
	if node == nil || node.Line <= 0 || node.Line > len(r.lines) {
		return message
	}

	lineText := strings.TrimSpace(r.lines[node.Line-1])
	return fmt.Sprintf("%s (line %d: %s)", message, node.Line, lineText)
}

func NormalizeSchemaPath(path string) string {
	if path == "(root)" {
		return ""
	}
	return path
}

func ValidateSchemaBytes(schema, data []byte, source string) error {
	var document any
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("failed to parse config file: %s", err)
	}

	lineResolver, err := NewLineResolver(data)
	if err != nil {
		lineResolver = nil
	}

	return ValidateDocument(schema, document, source, lineResolver)
}

func ValidateDocument(schema []byte, document any, source string, resolver *LineResolver) error {
	return validateDocument(jsonSchemaValidator{}, schema, document, source, resolver)
}

func validateDocument(validator schemaValidator, schema []byte, document any, source string, resolver *LineResolver) error {
	issues, err := validator.Validate(schema, document)
	if err != nil || len(issues) == 0 {
		return err
	}

	messages := make([]string, 0, len(issues))
	for _, issue := range issues {
		messages = append(messages, resolver.annotate(slices.Values(issue.path), issue.message))
	}
	slices.Sort(messages)

	header := "config schema validation failed"
	if source != "" {
		header += fmt.Sprintf(" (%s)", source)
	}
	return fmt.Errorf("%s:\n- %s", header, strings.Join(messages, "\n- "))
}

func findYAMLNode(root *yamlv3.Node, path iter.Seq[string]) *yamlv3.Node {
	if root == nil {
		return nil
	}

	current := root
	if current.Kind == yamlv3.DocumentNode && len(current.Content) > 0 {
		current = current.Content[0]
	}

	for token := range path {
		if current == nil {
			return nil
		}

		switch current.Kind {
		case yamlv3.DocumentNode:
			if len(current.Content) == 0 {
				return nil
			}
			current = current.Content[0]
		case yamlv3.MappingNode:
			next := (*yamlv3.Node)(nil)
			for i := 0; i < len(current.Content)-1; i += 2 {
				if current.Content[i].Value == token {
					next = current.Content[i+1]
					break
				}
			}
			current = next
		case yamlv3.SequenceNode:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(current.Content) {
				return nil
			}
			current = current.Content[index]
		case yamlv3.ScalarNode, yamlv3.AliasNode:
			return nil
		default:
			return nil
		}
	}

	return current
}
