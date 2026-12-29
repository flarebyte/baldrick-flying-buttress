// purpose: Projects JSON, YAML, and CSV inputs into JSON-compatible values.
// responsibilities: reject non-portable or ambiguous input; preserve exact numbers, CSV string cells, and source locations
// architecture_notes: Projection is pure and does not open files. Callers own confined reads and schema validation.
package documents

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
	"gopkg.in/yaml.v3"
)

type SourceLocation struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

type ProjectedDocument struct {
	Value     any
	Locations map[string]SourceLocation
}

type ParseError struct {
	Message      string
	InstancePath string
	Line         int
	Column       int
}

func (e *ParseError) Error() string { return e.Message }

func Project(filename string, data []byte) (ProjectedDocument, error) {
	if err := safety.CheckDocumentFileSize(int64(len(data))); err != nil {
		return ProjectedDocument{}, err
	}
	if !utf8.Valid(data) {
		return ProjectedDocument{}, &ParseError{Message: "document is not valid UTF-8"}
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".json":
		value, err := parseJSON(data)
		if err != nil {
			return ProjectedDocument{}, err
		}
		return ProjectedDocument{Value: value, Locations: map[string]SourceLocation{}}, nil
	case ".yaml", ".yml":
		return parseYAML(data)
	case ".csv":
		return parseCSV(data)
	default:
		return ProjectedDocument{}, fmt.Errorf("unsupported document format %q", ext)
	}
}

func parseJSON(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, &ParseError{Message: "JSON input is not valid UTF-8"}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := readJSONValue(decoder, "")
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, &ParseError{Message: "JSON input contains trailing content"}
		}
		return nil, &ParseError{Message: fmt.Sprintf("read trailing JSON content: %v", err)}
	}
	return value, nil
}

func readJSONValue(decoder *json.Decoder, pointer string) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, &ParseError{Message: fmt.Sprintf("parse JSON: %v", err), InstancePath: pointer}
	}
	switch value := token.(type) {
	case json.Delim:
		switch value {
		case '{':
			object := make(map[string]any)
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, &ParseError{Message: fmt.Sprintf("parse JSON object key: %v", err), InstancePath: pointer}
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, &ParseError{Message: "JSON object key is not a string", InstancePath: pointer}
				}
				childPointer := pointer + "/" + escapePointerToken(key)
				if _, exists := object[key]; exists {
					return nil, &ParseError{Message: "duplicate JSON object key " + strconv.Quote(key), InstancePath: childPointer}
				}
				child, err := readJSONValue(decoder, childPointer)
				if err != nil {
					return nil, err
				}
				object[key] = child
			}
			if _, err := decoder.Token(); err != nil {
				return nil, &ParseError{Message: fmt.Sprintf("parse JSON object end: %v", err), InstancePath: pointer}
			}
			return object, nil
		case '[':
			array := make([]any, 0)
			for decoder.More() {
				child, err := readJSONValue(decoder, pointer+"/"+strconv.Itoa(len(array)))
				if err != nil {
					return nil, err
				}
				array = append(array, child)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, &ParseError{Message: fmt.Sprintf("parse JSON array end: %v", err), InstancePath: pointer}
			}
			return array, nil
		default:
			return nil, &ParseError{Message: "unexpected JSON delimiter", InstancePath: pointer}
		}
	default:
		return token, nil
	}
}

func parseYAML(data []byte) (ProjectedDocument, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := decoder.Decode(&root); err != nil {
		return ProjectedDocument{}, yamlParseError(err, "", 0, 0)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return ProjectedDocument{}, &ParseError{Message: "YAML input must contain exactly one document", Line: extra.Line, Column: extra.Column}
		}
		return ProjectedDocument{}, yamlParseError(err, "", 0, 0)
	}
	locations := make(map[string]SourceLocation)
	if len(root.Content) == 0 {
		return ProjectedDocument{Value: nil, Locations: locations}, nil
	}
	value, err := projectYAMLNode(root.Content[0], "", locations)
	if err != nil {
		return ProjectedDocument{}, err
	}
	return ProjectedDocument{Value: value, Locations: locations}, nil
}

func projectYAMLNode(node *yaml.Node, pointer string, locations map[string]SourceLocation) (any, error) {
	locations[pointer] = SourceLocation{Line: node.Line, Column: node.Column}
	if node.Kind == yaml.AliasNode || node.Alias != nil {
		return nil, yamlParseError(fmt.Errorf("aliases are not supported"), pointer, node.Line, node.Column)
	}
	switch node.Kind {
	case yaml.MappingNode:
		object := make(map[string]any, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			keyNode, valueNode := node.Content[i], node.Content[i+1]
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return nil, yamlParseError(fmt.Errorf("mapping keys must be strings"), pointer, keyNode.Line, keyNode.Column)
			}
			key := keyNode.Value
			if keyNode.Tag == "!!merge" {
				return nil, yamlParseError(fmt.Errorf("merge keys are not supported"), pointer, keyNode.Line, keyNode.Column)
			}
			childPointer := pointer + "/" + escapePointerToken(key)
			if _, exists := object[key]; exists {
				return nil, yamlParseError(fmt.Errorf("duplicate YAML mapping key %q", key), childPointer, keyNode.Line, keyNode.Column)
			}
			value, err := projectYAMLNode(valueNode, childPointer, locations)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		return object, nil
	case yaml.SequenceNode:
		array := make([]any, 0, len(node.Content))
		for i, child := range node.Content {
			value, err := projectYAMLNode(child, pointer+"/"+strconv.Itoa(i), locations)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		return array, nil
	case yaml.ScalarNode:
		value, err := projectYAMLScalar(node)
		if err != nil {
			return nil, yamlParseError(err, pointer, node.Line, node.Column)
		}
		return value, nil
	default:
		return nil, yamlParseError(fmt.Errorf("unsupported YAML node"), pointer, node.Line, node.Column)
	}
}

func projectYAMLScalar(node *yaml.Node) (any, error) {
	switch node.Tag {
	case "!!str":
		return node.Value, nil
	case "!!null":
		return nil, nil
	case "!!bool":
		return strconv.ParseBool(node.Value)
	case "!!int", "!!float":
		if !json.Valid([]byte(node.Value)) || node.Value == "true" || node.Value == "false" || node.Value == "null" {
			return nil, fmt.Errorf("numeric scalar is not a JSON number")
		}
		return json.Number(node.Value), nil
	default:
		return nil, fmt.Errorf("custom or non-JSON YAML scalar tag %q is not supported", node.Tag)
	}
}

func parseCSV(data []byte) (ProjectedDocument, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false
	columns, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return ProjectedDocument{}, &ParseError{Message: "CSV input is missing its header row"}
		}
		return ProjectedDocument{}, &ParseError{Message: fmt.Sprintf("parse CSV header: %v", err)}
	}
	seen := make(map[string]struct{}, len(columns))
	for i, name := range columns {
		line, column := reader.FieldPos(i)
		if name == "" {
			return ProjectedDocument{}, &ParseError{Message: "CSV header must not be empty", InstancePath: "/columns/" + strconv.Itoa(i), Line: line, Column: column}
		}
		if _, exists := seen[name]; exists {
			return ProjectedDocument{}, &ParseError{Message: fmt.Sprintf("duplicate CSV header %q", name), InstancePath: "/columns/" + strconv.Itoa(i), Line: line, Column: column}
		}
		seen[name] = struct{}{}
	}
	locations := make(map[string]SourceLocation, len(columns))
	columnValues := make([]any, len(columns))
	for i, name := range columns {
		columnValues[i] = name
		line, column := reader.FieldPos(i)
		locations["/columns/"+strconv.Itoa(i)] = SourceLocation{Line: line, Column: column}
	}
	rows := make([]any, 0)
	for record := 1; ; record++ {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ProjectedDocument{}, &ParseError{Message: fmt.Sprintf("parse CSV row: %v", err)}
		}
		if len(row) != len(columns) {
			line, column := reader.FieldPos(0)
			return ProjectedDocument{}, &ParseError{Message: fmt.Sprintf("CSV row has %d cells; expected %d", len(row), len(columns)), InstancePath: "/rows/" + strconv.Itoa(record-1), Line: line, Column: column}
		}
		object := make(map[string]any, len(columns))
		for i, cell := range row {
			object[columns[i]] = cell
			line, column := reader.FieldPos(i)
			locations["/rows/"+strconv.Itoa(record-1)+"/"+escapePointerToken(columns[i])] = SourceLocation{Line: line, Column: column}
		}
		rows = append(rows, object)
	}
	return ProjectedDocument{
		Value:     map[string]any{"columns": columnValues, "rows": rows},
		Locations: locations,
	}, nil
}

func yamlParseError(err error, pointer string, line, column int) *ParseError {
	if line == 0 {
		var typeError *yaml.TypeError
		if errors.As(err, &typeError) {
			return &ParseError{Message: "parse YAML: " + err.Error(), InstancePath: pointer}
		}
	}
	return &ParseError{Message: "parse YAML: " + err.Error(), InstancePath: pointer, Line: line, Column: column}
}

func escapePointerToken(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}
