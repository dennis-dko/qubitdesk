package web_test

import (
	"encoding/json"
	"fmt"
	"math"
	"net/mail"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Every body the description gives carries an example, and every example is a
// body the description takes: no field it does not describe, every field it
// requires, each value of the type, format and range it gives.
//
// /api-docs prints the example beside the operation, inside a curl command
// somebody copies, so an example the server would refuse is the reference
// teaching the wrong request. Nothing else reads the examples, so nothing else
// would notice one falling behind a field that was renamed, tightened or
// dropped.
//
// A form is text whatever its fields hold, so an upload's example gives each
// value as a string, and the file by its name.
func TestEveryBodyCarriesAnExampleItDescribes(t *testing.T) {
	var document struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]*exampleSchema `json:"schemas"`
		} `json:"components"`
	}

	if err := json.Unmarshal([]byte(asset(t, "/openapi.json")), &document); err != nil {
		t.Fatalf("the served openapi.json is not valid JSON: %v", err)
	}

	check := exampleCheck{schemas: document.Components.Schemas}
	bodies := 0

	for _, address := range sortedKeys(document.Paths) {
		for _, method := range sortedKeys(document.Paths[address]) {
			var operation struct {
				Body *struct {
					Content map[string]struct {
						Schema  *exampleSchema  `json:"schema"`
						Example json.RawMessage `json:"example"`
					} `json:"content"`
				} `json:"requestBody"`
			}

			// Path-level members such as parameters are not operations.
			if json.Unmarshal(document.Paths[address][method], &operation) != nil || operation.Body == nil {
				continue
			}

			for media, content := range operation.Body.Content {
				bodies++
				route := strings.ToUpper(method) + " " + address

				if content.Example == nil {
					t.Errorf("%s gives no example of its %s body", route, media)

					continue
				}

				var example any
				if err := json.Unmarshal(content.Example, &example); err != nil {
					t.Fatalf("%s has an example that does not read: %v", route, err)
				}

				for _, problem := range check.problems(example, content.Schema, "", media == "multipart/form-data") {
					t.Errorf("%s: the example %s", route, problem)
				}
			}
		}
	}

	if bodies == 0 {
		t.Fatal("no body was found in openapi.json; the document changed shape and this guard reads nothing")
	}
}

// exampleSchema is what an example is held to: the keywords openapi.json uses.
type exampleSchema struct {
	Ref                  string                    `json:"$ref"`
	Type                 string                    `json:"type"`
	Format               string                    `json:"format"`
	Nullable             bool                      `json:"nullable"`
	Enum                 []any                     `json:"enum"`
	Required             []string                  `json:"required"`
	Properties           map[string]*exampleSchema `json:"properties"`
	Items                *exampleSchema            `json:"items"`
	AdditionalProperties *exampleSchema            `json:"additionalProperties"`
	Minimum              *float64                  `json:"minimum"`
	Maximum              *float64                  `json:"maximum"`
	ExclusiveMinimum     bool                      `json:"exclusiveMinimum"`
	MinLength            *int                      `json:"minLength"`
	MaxLength            *int                      `json:"maxLength"`
	MinItems             *int                      `json:"minItems"`
	MaxItems             *int                      `json:"maxItems"`
}

// exampleCheck holds an example to its schema, following references into the
// document's own.
type exampleCheck struct {
	schemas map[string]*exampleSchema
}

// problems says what is wrong with value as an instance of schema, each
// sentence naming where; form is a multipart body, whose values are all text.
func (c exampleCheck) problems(value any, schema *exampleSchema, where string, form bool) []string {
	schema = c.resolve(schema)
	if schema == nil {
		return nil
	}

	at := where
	if at == "" {
		at = "the body"
	}

	if value == nil {
		if schema.Nullable {
			return nil
		}

		return []string{fmt.Sprintf("gives %s as null, which the description does not allow", at)}
	}

	if len(schema.Enum) > 0 && !slices.ContainsFunc(schema.Enum, func(each any) bool { return reflect.DeepEqual(each, value) }) {
		return []string{fmt.Sprintf("gives %s as %s, which is not one of %s", at, asJSON(value), asJSON(schema.Enum))}
	}

	if form && where != "" {
		if _, isText := value.(string); !isText {
			return []string{fmt.Sprintf("gives the form field %s as %T, and a form carries only text", at, value)}
		}

		return nil
	}

	switch schema.Type {
	case "object":
		return c.objectProblems(value, schema, where, at, form)
	case "array":
		return c.arrayProblems(value, schema, where, at)
	case "string":
		return stringProblems(value, schema, at)
	case "number", "integer":
		return numberProblems(value, schema, at)
	case "boolean":
		if _, isBool := value.(bool); !isBool {
			return []string{fmt.Sprintf("gives %s as %T, and the description says boolean", at, value)}
		}
	}

	return nil
}

func (c exampleCheck) objectProblems(value any, schema *exampleSchema, where, at string, form bool) []string {
	object, isObject := value.(map[string]any)
	if !isObject {
		return []string{fmt.Sprintf("gives %s as %T, and the description says object", at, value)}
	}

	var out []string

	for _, name := range schema.Required {
		if _, isThere := object[name]; !isThere {
			out = append(out, fmt.Sprintf("leaves out %s, which the description requires", join(where, name)))
		}
	}

	// An object that names nothing it holds is one the description leaves open,
	// as a passkey's credential is: the browser's to write.
	if len(schema.Properties) == 0 && schema.AdditionalProperties == nil {
		return out
	}

	for _, name := range sortedKeys(object) {
		field, isDescribed := schema.Properties[name]
		if !isDescribed {
			field = schema.AdditionalProperties
		}

		if field == nil {
			out = append(out, fmt.Sprintf("names %s, which the description does not", join(where, name)))

			continue
		}

		out = append(out, c.problems(object[name], field, join(where, name), form)...)
	}

	return out
}

func (c exampleCheck) arrayProblems(value any, schema *exampleSchema, where, at string) []string {
	list, isList := value.([]any)
	if !isList {
		return []string{fmt.Sprintf("gives %s as %T, and the description says array", at, value)}
	}

	var out []string

	if schema.MinItems != nil && len(list) < *schema.MinItems || schema.MaxItems != nil && len(list) > *schema.MaxItems {
		out = append(out, fmt.Sprintf("gives %s %d items, outside what the description allows", at, len(list)))
	}

	for i, item := range list {
		out = append(out, c.problems(item, schema.Items, fmt.Sprintf("%s[%d]", where, i), false)...)
	}

	return out
}

func stringProblems(value any, schema *exampleSchema, at string) []string {
	text, isText := value.(string)
	if !isText {
		return []string{fmt.Sprintf("gives %s as %T, and the description says string", at, value)}
	}

	length := utf8.RuneCountInString(text)
	if schema.MinLength != nil && length < *schema.MinLength || schema.MaxLength != nil && length > *schema.MaxLength {
		return []string{fmt.Sprintf("gives %s %d characters, outside what the description allows", at, length)}
	}

	var err error

	switch schema.Format {
	case "date":
		_, err = time.Parse(time.DateOnly, text)
	case "date-time":
		_, err = time.Parse(time.RFC3339, text)
	case "email":
		_, err = mail.ParseAddress(text)
	}

	if err != nil {
		return []string{fmt.Sprintf("gives %s as %q, which is no %s: %v", at, text, schema.Format, err)}
	}

	return nil
}

func numberProblems(value any, schema *exampleSchema, at string) []string {
	figure, isFigure := value.(float64)

	switch {
	case !isFigure:
		return []string{fmt.Sprintf("gives %s as %T, and the description says %s", at, value, schema.Type)}
	case schema.Type == "integer" && figure != math.Trunc(figure):
		return []string{fmt.Sprintf("gives %s as %v, and the description says integer", at, figure)}
	case schema.Minimum != nil && (figure < *schema.Minimum || schema.ExclusiveMinimum && figure == *schema.Minimum),
		schema.Maximum != nil && figure > *schema.Maximum:
		return []string{fmt.Sprintf("gives %s as %v, outside what the description allows", at, figure)}
	}

	return nil
}

// resolve follows a reference into the document's schemas.
func (c exampleCheck) resolve(schema *exampleSchema) *exampleSchema {
	for range 5 {
		if schema == nil || schema.Ref == "" {
			return schema
		}

		schema = c.schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
	}

	return nil
}

func asJSON(value any) string {
	out, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}

	return string(out)
}

func join(where, name string) string {
	if where == "" {
		return name
	}

	return where + "." + name
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}
