// Package validation implements the framework's request validator. Rules are
// expressed as pipe-delimited strings, e.g. "required|email|max:255".
package validation

import (
	"fmt"
	"mime/multipart"
	"net/mail"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Errors maps field names to their validation messages.
type Errors map[string][]string

// Any reports whether there are errors.
func (e Errors) Any() bool { return len(e) > 0 }

// First returns the first message for a field.
func (e Errors) First(field string) string {
	if messages := e[field]; len(messages) > 0 {
		return messages[0]
	}
	return ""
}

// Database is implemented by the application to support unique/exists rules.
type Database interface {
	// Unique reports whether another row already uses the value.
	Unique(table, column string, value any, exceptID string) (bool, error)
	// Exists reports whether a row with the value exists.
	Exists(table, column string, value any) (bool, error)
}

// Validator validates a data map against a rule set.
type Validator struct {
	data     map[string]any
	rules    map[string]string
	messages map[string]string
	db       Database
	errors   Errors
}

// New creates a validator for the supplied data.
func New(data map[string]any) *Validator {
	if data == nil {
		data = map[string]any{}
	}
	return &Validator{data: data, messages: map[string]string{}}
}

// Rules assigns the field rules.
func (v *Validator) Rules(rules map[string]string) *Validator {
	v.rules = rules
	return v
}

// WithDB attaches the database checker used by unique/exists.
func (v *Validator) WithDB(db Database) *Validator {
	v.db = db
	return v
}

// Custom adds custom messages keyed by "field.rule".
func (v *Validator) Custom(messages map[string]string) *Validator {
	for key, message := range messages {
		v.messages[key] = message
	}
	return v
}

// Validate runs the rules and returns a *ValidationError when invalid.
func (v *Validator) Validate() error {
	v.errors = Errors{}
	for field, ruleString := range v.rules {
		value, present := v.data[field]
		if !present {
			value = nil
		}
		rules := strings.Split(ruleString, "|")
		nullable := false
		required := false
		for _, rule := range rules {
			name, _, _ := strings.Cut(rule, ":")
			if name == "nullable" {
				nullable = true
			}
			if name == "required" {
				required = true
			}
		}
		if nullable && isEmpty(value) && !required {
			continue
		}
		for _, raw := range rules {
			raw = strings.TrimSpace(raw)
			if raw == "" || raw == "nullable" || raw == "sometimes" {
				continue
			}
			name, parameterString, _ := strings.Cut(raw, ":")
			params := []string{}
			if parameterString != "" {
				params = strings.Split(parameterString, ",")
			}
			if name != "required" && isEmpty(value) {
				continue
			}
			message, ok := v.check(field, name, params, value)
			if !ok {
				v.addError(field, name, message, params)
			}
		}
	}
	if len(v.errors) > 0 {
		return &ValidationError{Errors: v.errors}
	}
	return nil
}

// Errors returns the collected errors.
func (v *Validator) Errors() Errors { return v.errors }

// Fails reports whether the last validation run failed.
func (v *Validator) Fails() bool { return len(v.errors) > 0 }

// ValidationError is returned by Validate.
type ValidationError struct {
	Errors Errors
}

func (e *ValidationError) Error() string { return "the given data was invalid" }

// First returns the first error for a field.
func (e *ValidationError) First(field string) string { return e.Errors.First(field) }

func (v *Validator) addError(field, rule, message string, params []string) {
	custom := v.messages[field+"."+rule]
	if custom == "" {
		custom = v.messages[rule]
	}
	if custom != "" {
		message = custom
	}
	message = strings.ReplaceAll(message, ":attribute", field)
	message = strings.ReplaceAll(message, ":field", field)
	for index, param := range params {
		message = strings.ReplaceAll(message, ":"+strconv.Itoa(index+1), param)
	}
	if strings.Contains(message, ":min") {
		message = strings.ReplaceAll(message, ":min", first(params))
	}
	if strings.Contains(message, ":max") {
		message = strings.ReplaceAll(message, ":max", second(params))
	}
	if strings.Contains(message, ":other") {
		message = strings.ReplaceAll(message, ":other", first(params))
	}
	if strings.Contains(message, ":values") {
		message = strings.ReplaceAll(message, ":values", strings.Join(params, ", "))
	}
	v.errors[field] = append(v.errors[field], message)
}

func (v *Validator) check(field, rule string, params []string, value any) (string, bool) {
	switch rule {
	case "required":
		if isEmpty(value) {
			return messageFor("required"), false
		}
	case "string":
		if _, ok := value.(string); !ok {
			if _, ok := value.([]byte); !ok {
				return messageFor("string"), false
			}
		}
	case "integer":
		if !isInteger(value) {
			return messageFor("integer"), false
		}
	case "numeric":
		if !isNumeric(value) {
			return messageFor("numeric"), false
		}
	case "boolean":
		if !isBoolean(value) {
			return messageFor("boolean"), false
		}
	case "array":
		if !isSlice(value) {
			return messageFor("array"), false
		}
	case "email":
		if !isEmail(asString(value)) {
			return messageFor("email"), false
		}
	case "url":
		parsed, err := url.ParseRequestURI(asString(value))
		if err != nil || parsed.Scheme == "" {
			return messageFor("url"), false
		}
	case "ip":
		if !regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$|^[0-9a-fA-F:]+$`).MatchString(asString(value)) {
			return messageFor("ip"), false
		}
	case "date":
		if _, ok := toTime(asString(value)); !ok {
			return messageFor("date"), false
		}
	case "alpha":
		if !regexp.MustCompile(`^[A-Za-z]+$`).MatchString(asString(value)) {
			return messageFor("alpha"), false
		}
	case "alpha_num":
		if !regexp.MustCompile(`^[A-Za-z0-9]+$`).MatchString(asString(value)) {
			return messageFor("alpha_num"), false
		}
	case "alpha_dash":
		if !regexp.MustCompile(`^[A-Za-z0-9_-]+$`).MatchString(asString(value)) {
			return messageFor("alpha_dash"), false
		}
	case "accepted":
		if !isAccepted(value) {
			return messageFor("accepted"), false
		}
	case "min":
		if !compareSize(value, params, func(actual, expected float64) bool { return actual >= expected }) {
			return messageFor("min"), false
		}
	case "max":
		if !compareSize(value, params, func(actual, expected float64) bool { return actual <= expected }) {
			return messageFor("max"), false
		}
	case "between":
		if !betweenSize(value, params) {
			return messageFor("between"), false
		}
	case "size":
		if !sizeEquals(value, params) {
			return messageFor("size"), false
		}
	case "in":
		if !inList(asString(value), params) {
			return messageFor("in"), false
		}
	case "not_in":
		if inList(asString(value), params) {
			return messageFor("not_in"), false
		}
	case "regex":
		pattern := strings.Join(params, ",")
		compiled, err := regexp.Compile(pattern)
		if err != nil || !compiled.MatchString(asString(value)) {
			return messageFor("regex"), false
		}
	case "same":
		if asString(value) != asString(v.data[first(params)]) {
			return messageFor("same"), false
		}
	case "different":
		if asString(value) == asString(v.data[first(params)]) {
			return messageFor("different"), false
		}
	case "confirmed":
		if asString(value) != asString(v.data[field+"_confirmation"]) {
			return messageFor("confirmed"), false
		}
	case "starts_with":
		matched := false
		for _, prefix := range params {
			if strings.HasPrefix(asString(value), prefix) {
				matched = true
			}
		}
		if !matched {
			return messageFor("starts_with"), false
		}
	case "ends_with":
		matched := false
		for _, suffix := range params {
			if strings.HasSuffix(asString(value), suffix) {
				matched = true
			}
		}
		if !matched {
			return messageFor("ends_with"), false
		}
	case "gt":
		if !v.numericCompare(value, params, func(a, b float64) bool { return a > b }) {
			return messageFor("gt"), false
		}
	case "gte":
		if !v.numericCompare(value, params, func(a, b float64) bool { return a >= b }) {
			return messageFor("gte"), false
		}
	case "lt":
		if !v.numericCompare(value, params, func(a, b float64) bool { return a < b }) {
			return messageFor("lt"), false
		}
	case "lte":
		if !v.numericCompare(value, params, func(a, b float64) bool { return a <= b }) {
			return messageFor("lte"), false
		}
	case "unique":
		if v.db == nil || len(params) == 0 {
			return "", true
		}
		column := field
		if len(params) > 1 && params[1] != "" {
			column = params[1]
		}
		except := ""
		if len(params) > 2 {
			except = params[2]
		}
		duplicate, err := v.db.Unique(params[0], column, value, except)
		if err != nil || duplicate {
			return messageFor("unique"), false
		}
	case "exists":
		if v.db == nil || len(params) == 0 {
			return "", true
		}
		column := field
		if len(params) > 1 && params[1] != "" {
			column = params[1]
		}
		exists, err := v.db.Exists(params[0], column, value)
		if err != nil || !exists {
			return messageFor("exists"), false
		}
	case "file":
		if header, ok := asFile(value); !ok || header == nil {
			return messageFor("file"), false
		}
	case "image":
		header, ok := asFile(value)
		if !ok || header == nil || !isImage(header.Filename) {
			return messageFor("image"), false
		}
	case "mimes":
		header, ok := asFile(value)
		if !ok || header == nil {
			return messageFor("mimes"), false
		}
		extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), ".")
		if !inList(extension, params) {
			return messageFor("mimes"), false
		}
	case "mimetypes":
		header, ok := asFile(value)
		if !ok || header == nil {
			return messageFor("mimetypes"), false
		}
		contentType := header.Header.Get("Content-Type")
		matched := false
		for _, candidate := range params {
			if strings.EqualFold(contentType, candidate) {
				matched = true
			}
		}
		if !matched {
			return messageFor("mimetypes"), false
		}
	case "max_size":
		header, ok := asFile(value)
		if !ok || header == nil || !headerSize(header, params, false) {
			return messageFor("max_size"), false
		}
	case "min_size":
		header, ok := asFile(value)
		if !ok || header == nil || !headerSize(header, params, true) {
			return messageFor("min_size"), false
		}
	default:
		return "", true
	}
	return "", true
}

func messageFor(rule string) string {
	if message, ok := defaultMessages[rule]; ok {
		return message
	}
	return "The :attribute field is invalid."
}

var defaultMessages = map[string]string{
	"required":    "The :attribute field is required.",
	"string":      "The :attribute field must be a string.",
	"integer":     "The :attribute field must be an integer.",
	"numeric":     "The :attribute field must be a number.",
	"boolean":     "The :attribute field must be true or false.",
	"array":       "The :attribute field must be an array.",
	"email":       "The :attribute field must be a valid email address.",
	"url":         "The :attribute field must be a valid URL.",
	"ip":          "The :attribute field must be a valid IP address.",
	"date":        "The :attribute field must be a valid date.",
	"alpha":       "The :attribute field may only contain letters.",
	"alpha_num":   "The :attribute field may only contain letters and numbers.",
	"alpha_dash":  "The :attribute field may only contain letters, numbers, dashes and underscores.",
	"accepted":    "The :attribute field must be accepted.",
	"min":         "The :attribute field must be at least :min characters.",
	"max":         "The :attribute field may not be greater than :max characters.",
	"between":     "The :attribute field must be between :min and :max.",
	"size":        "The :attribute field must be exactly :size.",
	"in":          "The selected :attribute is invalid.",
	"not_in":      "The selected :attribute is invalid.",
	"regex":       "The :attribute field format is invalid.",
	"same":        "The :attribute field must match :other.",
	"different":   "The :attribute field must differ from :other.",
	"confirmed":   "The :attribute confirmation does not match.",
	"starts_with": "The :attribute field must start with one of the allowed values.",
	"ends_with":   "The :attribute field must end with one of the allowed values.",
	"gt":          "The :attribute field must be greater than :other.",
	"gte":         "The :attribute field must be greater than or equal to :other.",
	"lt":          "The :attribute field must be less than :other.",
	"lte":         "The :attribute field must be less than or equal to :other.",
	"unique":      "The :attribute has already been taken.",
	"exists":      "The selected :attribute is invalid.",
	"file":        "The :attribute must be a file.",
	"image":       "The :attribute must be an image.",
	"mimes":       "The :attribute must be a file of type: :values.",
	"mimetypes":   "The :attribute must be a file of type: :values.",
	"max_size":    "The :attribute may not be larger than :max kilobytes.",
	"min_size":    "The :attribute must be at least :min kilobytes.",
}

func first(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

func second(values []string) string {
	if len(values) > 1 {
		return values[1]
	}
	return first(values)
}

func isEmpty(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	case []byte:
		return len(strings.TrimSpace(string(typed))) == 0
	default:
		if file, ok := asFile(value); ok && file != nil {
			return file.Size == 0 && file.Filename == ""
		}
		return false
	}
}

func asString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case bool:
		return strconv.FormatBool(typed)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func isInteger(value any) bool {
	switch typed := value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	case float64:
		return typed == float64(int64(typed))
	case string:
		_, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return err == nil
	}
	return false
}

func isNumeric(value any) bool {
	switch typed := value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	case string:
		_, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return err == nil
	}
	return false
}

func isBoolean(value any) bool {
	switch typed := value.(type) {
	case bool:
		return true
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "0", "true", "false", "on", "off", "yes", "no":
			return true
		}
	case int, float64:
		number, _ := toFloat(value)
		return number == 0 || number == 1
	}
	return false
}

func isAccepted(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "yes", "on", "1", "true":
			return true
		}
	case float64:
		return typed == 1
	case int:
		return typed == 1
	}
	return false
}

func isSlice(value any) bool {
	switch value.(type) {
	case []any, []string, []int, []int64, map[string]any:
		return true
	}
	return false
}

func isEmail(value string) bool {
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && strings.Contains(value, "@")
}

func toFloat(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	}
	return 0, false
}

func lengthOf(value any) (float64, bool) {
	if file, ok := asFile(value); ok && file != nil {
		return float64(file.Size) / 1024.0, true
	}
	if isSlice(value) {
		switch typed := value.(type) {
		case []any:
			return float64(len(typed)), true
		case []string:
			return float64(len(typed)), true
		case []int:
			return float64(len(typed)), true
		case []int64:
			return float64(len(typed)), true
		case map[string]any:
			return float64(len(typed)), true
		}
	}
	if value != nil && !isNumeric(value) {
		return float64(utf8.RuneCountInString(asString(value))), true
	}
	return 0, false
}

func compareSize(value any, params []string, compare func(float64, float64) bool) bool {
	expected, ok := toFloat(first(params))
	if !ok {
		return true
	}
	if number, ok := toFloat(value); ok && !isStringValue(value) && !isSlice(value) {
		return compare(number, expected)
	}
	actual, ok := lengthOf(value)
	if !ok {
		return true
	}
	return compare(actual, expected)
}

func betweenSize(value any, params []string) bool {
	min, okMin := toFloat(first(params))
	max, okMax := toFloat(second(params))
	if !okMin || !okMax {
		return true
	}
	if number, ok := toFloat(value); ok && !isStringValue(value) && !isSlice(value) {
		return number >= min && number <= max
	}
	actual, ok := lengthOf(value)
	return !ok || (actual >= min && actual <= max)
}

func sizeEquals(value any, params []string) bool {
	expected, ok := toFloat(first(params))
	if !ok {
		return true
	}
	if number, ok := toFloat(value); ok && !isStringValue(value) && !isSlice(value) {
		return number == expected
	}
	actual, ok := lengthOf(value)
	return !ok || actual == expected
}

func (v *Validator) numericCompare(value any, params []string, compare func(float64, float64) bool) bool {
	actual, ok := toFloat(value)
	if !ok {
		return false
	}
	other, ok := toFloat(v.dataLookup(first(params)))
	if !ok {
		expected, okParam := toFloat(first(params))
		if !okParam {
			return true
		}
		other = expected
	}
	return compare(actual, other)
}

// dataLookup is set on the validator before rules run; it lets numeric
// comparison rules refer to another field.
func (v *Validator) dataLookup(field string) any {
	return v.data[field]
}

func isStringValue(value any) bool {
	_, ok := value.(string)
	return ok
}

func toTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
		"01/02/2006",
		"02/01/2006",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func inList(value string, list []string) bool {
	for _, candidate := range list {
		if strings.EqualFold(strings.TrimSpace(candidate), value) {
			return true
		}
	}
	return false
}

func asFile(value any) (*multipart.FileHeader, bool) {
	if header, ok := value.(*multipart.FileHeader); ok {
		return header, true
	}
	return nil, false
}

func isImage(filename string) bool {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg", ".avif":
		return true
	}
	return false
}

func headerSize(header *multipart.FileHeader, params []string, minimum bool) bool {
	limit, ok := toFloat(first(params))
	if !ok {
		return true
	}
	kilobytes := float64(header.Size) / 1024.0
	if minimum {
		return kilobytes >= limit
	}
	return kilobytes <= limit
}
