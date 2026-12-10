package domain

import (
	"errors"
	"strings"
	"testing"
)

func ptr(s string) *string { return &s }

func TestRegisterUserInput_Validate(t *testing.T) {
	tests := []struct {
		name        string
		input       RegisterUserInput
		wantInvalid []string
	}{
		{"valid", RegisterUserInput{Name: "Alice", Email: "alice@example.com", Password: "secret123"}, nil},
		{"all missing", RegisterUserInput{}, []string{"name", "email", "password"}},
		{"bad email", RegisterUserInput{Name: "A", Email: "not-an-email", Password: "secret123"}, []string{"email"}},
		{"email without domain dot", RegisterUserInput{Name: "A", Email: "a@localhost", Password: "secret123"}, []string{"email"}},
		{"email with display name", RegisterUserInput{Name: "A", Email: "Alice <a@b.com>", Password: "secret123"}, []string{"email"}},
		{"short password", RegisterUserInput{Name: "A", Email: "a@b.com", Password: "short"}, []string{"password"}},
		{"long password", RegisterUserInput{Name: "A", Email: "a@b.com", Password: strings.Repeat("x", 73)}, []string{"password"}},
		{"long name", RegisterUserInput{Name: strings.Repeat("n", 101), Email: "a@b.com", Password: "secret123"}, []string{"name"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.input.Validate()
			assertInvalidFields(t, err, tt.wantInvalid)
		})
	}
}

func TestLoginInput_Validate(t *testing.T) {
	assertInvalidFields(t, LoginInput{Email: "a@b.com", Password: "x"}.Validate(), nil)
	assertInvalidFields(t, LoginInput{}.Validate(), []string{"email", "password"})
}

func TestUpdateUserInput_Validate(t *testing.T) {
	assertInvalidFields(t, UpdateUserInput{Name: ptr("Bob")}.Validate(), nil)
	assertInvalidFields(t, UpdateUserInput{Email: ptr("bob@example.com")}.Validate(), nil)
	assertInvalidFields(t, UpdateUserInput{}.Validate(), []string{"body"})
	assertInvalidFields(t, UpdateUserInput{Name: ptr(" "), Email: ptr("bad")}.Validate(), []string{"name", "email"})
}

func TestNormalizeEmail(t *testing.T) {
	if got := NormalizeEmail("  Alice@Example.COM "); got != "alice@example.com" {
		t.Fatalf("NormalizeEmail() = %q", got)
	}
}

func TestListUsersFilter_Normalize(t *testing.T) {
	tests := []struct {
		in, want ListUsersFilter
	}{
		{ListUsersFilter{}, ListUsersFilter{Limit: DefaultListLimit}},
		{ListUsersFilter{Limit: 1000, Offset: -5}, ListUsersFilter{Limit: MaxListLimit}},
		{ListUsersFilter{Limit: 10, Offset: 30}, ListUsersFilter{Limit: 10, Offset: 30}},
	}
	for _, tt := range tests {
		if got := tt.in.Normalize(); got != tt.want {
			t.Errorf("Normalize(%+v) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func assertInvalidFields(t *testing.T, err error, want []string) {
	t.Helper()
	if len(want) == 0 {
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		return
	}
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	got := make([]string, 0, len(verr.Fields))
	for _, f := range verr.Fields {
		got = append(got, f.Field)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("invalid fields = %v, want %v", got, want)
	}
}
