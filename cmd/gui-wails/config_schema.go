package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const secretConfigSentinel = "********"

func mergeConfigDefaults(schema map[string]any, values map[string]any) map[string]any {
	if values == nil {
		values = map[string]any{}
	}
	properties, _ := schema["properties"].(map[string]any)
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		if _, exists := values[key]; !exists {
			if defaultValue, ok := property["default"]; ok {
				values[key] = defaultValue
			}
		}
	}
	return values
}

func redactSecretConfig(schema map[string]any, values map[string]any) map[string]any {
	out := cloneMap(values)
	properties, _ := schema["properties"].(map[string]any)
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		if secret, _ := property["x-secret"].(bool); !secret {
			continue
		}
		if value, exists := out[key]; exists && valueString(value) != "" {
			out[key] = secretConfigSentinel
		}
	}
	return out
}

func preserveSecretConfig(
	schema map[string]any,
	current map[string]any,
	incoming map[string]any,
) map[string]any {
	out := cloneMap(incoming)
	properties, _ := schema["properties"].(map[string]any)
	for key, raw := range properties {
		property, _ := raw.(map[string]any)
		if secret, _ := property["x-secret"].(bool); !secret {
			continue
		}
		if valueString(out[key]) == secretConfigSentinel {
			if value, exists := current[key]; exists {
				out[key] = value
			} else {
				delete(out, key)
			}
		}
	}
	return out
}

func validateConfigSchemaFull(schema map[string]any, values map[string]any) error {
	if len(schema) == 0 {
		return nil
	}
	return validateSchemaValue(values, schema, "")
}

func validateSchemaValue(value any, schema map[string]any, path string) error {
	if schema == nil {
		return nil
	}
	if required, _ := schema["required"].(bool); required && value == nil {
		return schemaError(path, "不能为空")
	}
	if value == nil {
		return nil
	}

	if enumValues := anyList(schema["enum"]); len(enumValues) > 0 {
		matched := false
		for _, candidate := range enumValues {
			if fmt.Sprint(candidate) == valueString(value) {
				matched = true
				break
			}
		}
		if !matched {
			return schemaError(path, "必须是以下值之一："+fmt.Sprint(enumValues))
		}
	}
	if constant, exists := schema["const"]; exists && fmt.Sprint(constant) != valueString(value) {
		return schemaError(path, "必须等于固定值 "+fmt.Sprint(constant))
	}

	kind := strings.ToLower(valueString(schema["type"]))
	switch kind {
	case "", "any":
	case "string":
		text, ok := value.(string)
		if !ok {
			return schemaErrorWithTitle(path, schema, "需要文本")
		}
		if minimum, ok := numberConstraint(schema, "minLength"); ok &&
			float64(len([]rune(text))) < minimum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("至少需要 %d 个字符", int(minimum)))
		}
		if maximum, ok := numberConstraint(schema, "maxLength"); ok &&
			float64(len([]rune(text))) > maximum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("不能超过 %d 个字符", int(maximum)))
		}
		if pattern := valueString(schema["pattern"]); pattern != "" {
			matched, err := regexp.MatchString(pattern, text)
			if err != nil {
				return schemaErrorWithTitle(path, schema, "格式规则无效")
			}
			if !matched {
				return schemaErrorWithTitle(path, schema, "格式不符合要求")
			}
		}
	case "integer", "number":
		number, ok := numericValue(value)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return schemaErrorWithTitle(path, schema, "需要数字")
		}
		if kind == "integer" && math.Trunc(number) != number {
			return schemaErrorWithTitle(path, schema, "需要整数")
		}
		if minimum, ok := numberConstraint(schema, "minimum"); ok && number < minimum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("不能小于 %s", valueString(minimum)))
		}
		if maximum, ok := numberConstraint(schema, "maximum"); ok && number > maximum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("不能大于 %s", valueString(maximum)))
		}
		if minimum, ok := numberConstraint(schema, "exclusiveMinimum"); ok && number <= minimum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("必须大于 %s", valueString(minimum)))
		}
		if maximum, ok := numberConstraint(schema, "exclusiveMaximum"); ok && number >= maximum {
			return schemaErrorWithTitle(path, schema, fmt.Sprintf("必须小于 %s", valueString(maximum)))
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return schemaErrorWithTitle(path, schema, "需要布尔值")
		}
	case "array":
		items, ok := value.([]any)
		if !ok {
			return schemaError(path, "需要数组")
		}
		if minimum, ok := numberConstraint(schema, "minItems"); ok &&
			float64(len(items)) < minimum {
			return schemaError(path, fmt.Sprintf("至少需要 %d 项", int(minimum)))
		}
		if maximum, ok := numberConstraint(schema, "maxItems"); ok &&
			float64(len(items)) > maximum {
			return schemaError(path, fmt.Sprintf("不能超过 %d 项", int(maximum)))
		}
		itemSchema, _ := schema["items"].(map[string]any)
		for index, item := range items {
			if err := validateSchemaValue(item, itemSchema, path+"["+strconv.Itoa(index)+"]"); err != nil {
				return err
			}
		}
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			return schemaError(path, "需要对象")
		}
		properties, _ := schema["properties"].(map[string]any)
		required := stringList(schema["required"])
		for _, key := range required {
			fieldValue, exists := object[key]
			if !exists || fieldValue == nil || valueString(fieldValue) == "" {
				prop, _ := properties[key].(map[string]any)
				return schemaErrorWithTitle(joinSchemaPath(path, key), prop, "不能为空")
			}
		}
		for key, fieldValue := range object {
			rawProperty, declared := properties[key]
			if !declared {
				if additional, exists := schema["additionalProperties"].(bool); exists && !additional {
					return schemaError(joinSchemaPath(path, key), "不允许此字段")
				}
				continue
			}
			property, _ := rawProperty.(map[string]any)
			if err := validateSchemaValue(fieldValue, property, joinSchemaPath(path, key)); err != nil {
				return err
			}
		}
	default:
		return schemaError(path, "不支持的类型 "+kind)
	}
	return nil
}

func anyList(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	case []string:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = item
		}
		return out
	default:
		return nil
	}
}

func joinSchemaPath(parent, child string) string {
	if parent == "" {
		return child
	}
	return parent + "." + child
}

func schemaError(path, message string) error {
	if path == "" {
		return fmt.Errorf("%s", message)
	}
	return fmt.Errorf("%s：%s", path, message)
}

func schemaErrorWithTitle(path string, schema map[string]any, message string) error {
	title := strings.TrimSpace(valueString(schema["title"]))
	if path == "" {
		if title != "" {
			return fmt.Errorf("%s：%s", title, message)
		}
		return fmt.Errorf("%s", message)
	}
	if title != "" && title != path {
		return fmt.Errorf("%s（%s）：%s", title, path, message)
	}
	return fmt.Errorf("%s：%s", path, message)
}

func parseJSONConfigValue(raw string) (any, error) {
	var value any
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("JSON 格式无效：%w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return nil, fmt.Errorf("JSON 只能包含一个值")
	} else if err != io.EOF {
		return nil, fmt.Errorf("JSON 格式无效：%w", err)
	}
	return value, nil
}
