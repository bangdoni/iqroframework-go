package validation

import (
	"errors"
	"testing"
)

type fakeDB struct {
	unique map[string]bool
	exists map[string]bool
}

func (f fakeDB) Unique(table, column string, value any, exceptID string) (bool, error) {
	return f.unique[table+"."+column], nil
}

func (f fakeDB) Exists(table, column string, value any) (bool, error) {
	return f.exists[table+"."+column], nil
}

func TestValidatorPasses(t *testing.T) {
	validator := New(map[string]any{
		"name":                  "Doni",
		"email":                 "doni@example.com",
		"password":              "secret123",
		"password_confirmation": "secret123",
		"role":                  "admin",
	}).Rules(map[string]string{
		"name":     "required|min:2|max:100",
		"email":    "required|email",
		"password": "required|min:8|confirmed",
		"role":     "required|in:admin,editor",
	})

	if err := validator.Validate(); err != nil {
		t.Fatalf("expected validation to pass, got %v", err)
	}
	if validator.Fails() {
		t.Fatal("Fails should be false")
	}
}

func TestValidatorReportsEveryFailure(t *testing.T) {
	validator := New(map[string]any{
		"email": "not-an-email",
	}).Rules(map[string]string{
		"name":  "required",
		"email": "email",
	})

	err := validator.Validate()
	if err == nil {
		t.Fatal("expected a validation error")
	}
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	if invalid.First("name") == "" {
		t.Fatal("expected an error for name")
	}
	if invalid.First("email") == "" {
		t.Fatal("expected an error for email")
	}
}

func TestValidatorUniqueAndExists(t *testing.T) {
	validator := New(map[string]any{
		"email":   "taken@example.com",
		"team_id": "3",
	}).Rules(map[string]string{
		"email":   "required|unique:users,email",
		"team_id": "required|exists:teams,id",
	}).WithDB(fakeDB{
		unique: map[string]bool{"users.email": true},
		exists: map[string]bool{"teams.id": false},
	})

	if err := validator.Validate(); err == nil {
		t.Fatal("expected unique and exists violations")
	}
	if validator.Errors().First("email") == "" {
		t.Fatal("expected a unique error for email")
	}
	if validator.Errors().First("team_id") == "" {
		t.Fatal("expected an exists error for team_id")
	}
}

func TestValidatorAcceptsJSONNumbers(t *testing.T) {
	validator := New(map[string]any{
		"quantity": float64(2),
	}).Rules(map[string]string{
		"quantity": "required|integer|between:1,5",
	})
	if err := validator.Validate(); err != nil {
		t.Fatalf("expected JSON number to validate, got %v", err)
	}
}
