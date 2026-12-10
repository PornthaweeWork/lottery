package domain

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Validation limits.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 72 // bcrypt ignores bytes beyond 72
	MaxNameLength     = 100
)

// Validate checks that all registration fields are present and well formed.
func (in RegisterUserInput) Validate() error {
	verr := &ValidationError{}
	validateName(verr, in.Name)
	validateEmail(verr, in.Email)
	validatePassword(verr, in.Password)
	return verr.errorOrNil()
}

// Validate checks that the login fields are present.
func (in LoginInput) Validate() error {
	verr := &ValidationError{}
	if strings.TrimSpace(in.Email) == "" {
		verr.add("email", "is required")
	}
	if in.Password == "" {
		verr.add("password", "is required")
	}
	return verr.errorOrNil()
}

// Validate checks that at least one field is provided and that every
// provided field is well formed.
func (in UpdateUserInput) Validate() error {
	verr := &ValidationError{}
	if in.Name == nil && in.Email == nil {
		verr.add("body", "at least one of name or email is required")
		return verr
	}
	if in.Name != nil {
		validateName(verr, *in.Name)
	}
	if in.Email != nil {
		validateEmail(verr, *in.Email)
	}
	return verr.errorOrNil()
}

// NormalizeEmail trims spaces and lower-cases an email address so that the
// uniqueness constraint is case-insensitive.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateName(verr *ValidationError, name string) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		verr.add("name", "is required")
	case utf8.RuneCountInString(name) > MaxNameLength:
		verr.add("name", "must be at most 100 characters")
	}
}

func validateEmail(verr *ValidationError, email string) {
	email = strings.TrimSpace(email)
	if email == "" {
		verr.add("email", "is required")
		return
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		verr.add("email", "must be a valid email address")
	}
}

func validatePassword(verr *ValidationError, password string) {
	switch {
	case password == "":
		verr.add("password", "is required")
	case len(password) < MinPasswordLength:
		verr.add("password", "must be at least 8 characters")
	case len(password) > MaxPasswordLength:
		verr.add("password", "must be at most 72 bytes")
	}
}
