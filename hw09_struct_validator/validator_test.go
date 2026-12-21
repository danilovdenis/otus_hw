package hw09structvalidator

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type UserRole string

type (
	User struct {
		ID     string `json:"id" validate:"len:36"`
		Name   string
		Age    int             `validate:"min:18|max:50"`
		Email  string          `validate:"regexp:^\\w+@\\w+\\.\\w+$"`
		Role   UserRole        `validate:"in:admin,stuff"`
		Phones []string        `validate:"len:11"`
		meta   json.RawMessage //nolint:unused
	}

	App struct {
		Version string `validate:"len:5"`
	}

	Token struct {
		Header    []byte
		Payload   []byte
		Signature []byte
	}

	Response struct {
		Code int    `validate:"in:200,404,500"`
		Body string `json:"omitempty"`
	}

	Meta struct {
		Version int      `validate:"min:1"`
		Tags    []string `validate:"in:alpha,beta"`
	}

	Doc struct {
		Meta Meta   `validate:"nested"`
		Name string `validate:"len:4"`
	}

	Link struct {
		Meta   *Meta  `validate:"nested"`
		Target string `validate:"regexp:\\d+"`
	}
)

func validUser() User {
	return User{
		ID:     strings.Repeat("a", 36),
		Name:   "ignored",
		Age:    20,
		Email:  "user@example.com",
		Role:   "admin",
		Phones: []string{"12345678901", "09876543210"},
	}
}

func TestValidateOK(t *testing.T) {
	tests := []struct {
		name string
		in   interface{}
	}{
		{"empty struct", struct{}{}},
		{"valid user", validUser()},
		{"pointer to valid user", ptr(validUser())},
		{"app", App{Version: "1.2.3"}},
		{"response", Response{Code: 404}},
		{"token without tags", Token{Header: []byte{1, 2}}},
		{"nil pointer field nested", Link{Target: "123"}},
		{"nested pointer", Link{Meta: &Meta{Version: 1, Tags: []string{"beta"}}, Target: "42"}},
		{"nested struct", Doc{Meta: Meta{Version: 2, Tags: []string{"alpha"}}, Name: "docs"}},
		{"pointer to nested", ptr(Doc{Meta: Meta{Version: 7}, Name: "abcd"})},
		{"slice bounds", struct {
			V []int `validate:"min:0|max:10"`
		}{V: []int{0, 5, 10}}},
		{"numbers slices", struct {
			U []uint8 `validate:"in:1,2"`
		}{U: []uint8{1, 2}}},
		{"float without tags", struct{ F float64 }{F: 1.5}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Validate(tt.in); err != nil {
				t.Errorf("Validate(%T) = %v, want nil", tt.in, err)
			}
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}

func TestValidateValidationErrors(t *testing.T) {
	type want struct {
		field string
		err   error
	}

	tests := []struct {
		name string
		in   interface{}
		want []want
	}{
		{
			name: "user multiple fields",
			in: User{
				ID:     "short",
				Age:    17,
				Email:  "not-an-email",
				Role:   "root",
				Phones: []string{"12345678901", "short"},
			},
			want: []want{
				{"ID", ErrLen},
				{"Age", ErrMin},
				{"Email", ErrRegexp},
				{"Role", ErrIn},
				{"Phones[1]", ErrLen},
			},
		},
		{
			name: "age over max",
			in:   func() User { u := validUser(); u.Age = 51; return u }(),
			want: []want{{"Age", ErrMax}},
		},
		{
			name: "response code",
			in:   Response{Code: 301},
			want: []want{{"Code", ErrIn}},
		},
		{
			name: "ints slice bounds",
			in: struct {
				V []int `validate:"min:10|max:20"`
			}{V: []int{5, 15, 25}},
			want: []want{
				{"V[0]", ErrMin},
				{"V[2]", ErrMax},
			},
		},
		{
			name: "combined regexp and len",
			in: struct {
				S string `validate:"regexp:\\d+|len:5"`
			}{S: "12ab"},
			want: []want{
				{"S", ErrRegexp},
				{"S", ErrLen},
			},
		},
		{
			name: "number in set",
			in: struct {
				P int `validate:"in:256,1024"`
			}{P: 512},
			want: []want{{"P", ErrIn}},
		},
		{
			name: "strings in set",
			in: struct {
				S []string `validate:"in:foo,bar"`
			}{S: []string{"foo", "baz", "qux"}},
			want: []want{
				{"S[1]", ErrIn},
				{"S[2]", ErrIn},
			},
		},
		{
			name: "nested struct",
			in:   Doc{Meta: Meta{Version: 0, Tags: []string{"gamma"}}, Name: "ab"},
			want: []want{
				{"Meta.Version", ErrMin},
				{"Meta.Tags[0]", ErrIn},
				{"Name", ErrLen},
			},
		},
		{
			name: "unicode length by runes",
			in: struct {
				S string `validate:"len:3"`
			}{S: "привет"},
			want: []want{{"S", ErrLen}},
		},
		{
			name: "regexp full match required",
			in: struct {
				S string `validate:"regexp:\\d+"`
			}{S: "12ab34"},
			want: []want{{"S", ErrRegexp}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.in)
			if err == nil {
				t.Fatalf("Validate(%T) = nil, want ValidationErrors", tt.in)
			}

			var verrs ValidationErrors
			if !errors.As(err, &verrs) {
				t.Fatalf("Validate() error = %v (%T), want ValidationErrors", err, err)
			}

			if len(verrs) != len(tt.want) {
				t.Fatalf("got %d validation errors (%v), want %d", len(verrs), verrs, len(tt.want))
			}

			for i, w := range tt.want {
				if verrs[i].Field != w.field {
					t.Errorf("error[%d].Field = %q, want %q", i, verrs[i].Field, w.field)
				}

				if !errors.Is(verrs[i].Err, w.err) {
					t.Errorf("error[%d].Err = %v, want %v", i, verrs[i].Err, w.err)
				}
			}
		})
	}
}

func TestValidateProgramErrors(t *testing.T) {
	tests := []struct {
		name string
		in   interface{}
		want error
	}{
		{"int input", 42, ErrNotStruct},
		{"string input", "not a struct", ErrNotStruct},
		{"nil", nil, ErrNotStruct},
		{"nil pointer", (*User)(nil), ErrNotStruct},
		{"unknown rule", struct {
			A int `validate:"minx:1"`
		}{}, ErrInvalidTag},
		{"rule without argument", struct {
			A int `validate:"min"`
		}{}, ErrInvalidTag},
		{"broken regexp", struct {
			S string `validate:"regexp:("`
		}{}, ErrInvalidTag},
		{"non-numeric min", struct {
			A int `validate:"min:abc"`
		}{}, ErrInvalidTag},
		{"numeric rule on string", struct {
			S string `validate:"min:2"`
		}{"x"}, ErrInvalidTag},
		{"string rule on number", struct {
			A int `validate:"len:2"`
		}{1}, ErrInvalidTag},
		{"regexp rule on number", struct {
			A int `validate:"regexp:\\d+"`
		}{1}, ErrInvalidTag},
		{"unsupported kind", struct {
			B bool `validate:"in:true"`
		}{B: false}, ErrUnsupportedField},
		{"unsupported slice", struct {
			B []bool `validate:"in:true"`
		}{}, ErrUnsupportedField},
		{"nested on scalar", struct {
			A int `validate:"nested"`
		}{}, ErrNotStruct},
		{"nested combined", struct {
			M Meta `validate:"nested|len:1"`
		}{}, ErrInvalidTag},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("Validate() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestValidationErrorsMessage(t *testing.T) {
	err := Validate(struct {
		A int `validate:"min:5"`
	}{A: 1})

	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}

	if !errors.Is(err, ErrMin) {
		t.Errorf("errors.Is(err, ErrMin) = false for %v", err)
	}

	msg := err.Error()
	if !strings.Contains(msg, "A:") {
		t.Errorf("Error() = %q, want it to mention field A", msg)
	}
}

func TestValidationErrorsUnwrap(t *testing.T) {
	errs := ValidationErrors{
		{Field: "A", Err: ErrMin},
		{Field: "B", Err: ErrMax},
	}

	if !errors.Is(errs, ErrMin) || !errors.Is(errs, ErrMax) {
		t.Errorf("errors.Is over ValidationErrors = %v", errs)
	}

	if errors.Is(errs, ErrIn) {
		t.Error("errors.Is(errs, ErrIn) = true, want false")
	}
}
