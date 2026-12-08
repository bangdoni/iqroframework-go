// Package flash provides small helpers around session flash data, old input,
// and validation errors.
package flash

import "iqroframework/system/session"

// Flash stores a flash message, or reads one when no value is supplied.
func Flash(s *session.Session, key string, value ...any) any {
	if s == nil {
		return nil
	}
	return s.Flash(key, value...)
}

// Old returns previously submitted input.
func Old(s *session.Session, key string, fallback ...any) any {
	if s == nil {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return nil
	}
	return s.Old(key, fallback...)
}

// Errors returns validation errors from the previous request.
func Errors(s *session.Session) map[string][]string {
	if s == nil {
		return map[string][]string{}
	}
	return s.Errors()
}

// Error returns the first error for a field.
func Error(s *session.Session, key string) string {
	if s == nil {
		return ""
	}
	return s.Error(key)
}
