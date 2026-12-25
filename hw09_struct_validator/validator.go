package hw09structvalidator

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	ruleLen    = "len"
	ruleRegexp = "regexp"
	ruleIn     = "in"
	ruleMin    = "min"
	ruleMax    = "max"
	ruleNested = "nested"
)

var (
	ErrNotStruct        = errors.New("validated value is not a struct")
	ErrInvalidTag       = errors.New("invalid validate tag")
	ErrUnsupportedField = errors.New("unsupported field type")

	ErrLen    = errors.New("invalid string length")
	ErrRegexp = errors.New("string does not match regexp")
	ErrIn     = errors.New("value is not in the allowed set")
	ErrMin    = errors.New("value is less than allowed")
	ErrMax    = errors.New("value is greater than allowed")
)

var numberKinds = map[reflect.Kind]bool{
	reflect.Int: true, reflect.Int8: true, reflect.Int16: true, reflect.Int32: true, reflect.Int64: true,
	reflect.Uint: true, reflect.Uint8: true, reflect.Uint16: true, reflect.Uint32: true, reflect.Uint64: true,
}

type ValidationError struct {
	Field string
	Err   error
}

func (e ValidationError) Error() string {
	return e.Field + ": " + e.Err.Error()
}

func (e ValidationError) Unwrap() error {
	return e.Err
}

type ValidationErrors []ValidationError

func (v ValidationErrors) Error() string {
	msgs := make([]string, 0, len(v))
	for _, e := range v {
		msgs = append(msgs, e.Error())
	}

	return strings.Join(msgs, "; ")
}

func (v ValidationErrors) Unwrap() []error {
	errs := make([]error, 0, len(v))
	for _, e := range v {
		errs = append(errs, e)
	}

	return errs
}

func Validate(v interface{}) error {
	rv := reflect.ValueOf(v)

	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return fmt.Errorf("%w: nil %T", ErrNotStruct, v)
		}

		rv = rv.Elem()
	}

	if rv.Kind() != reflect.Struct {
		return fmt.Errorf("%w: %T", ErrNotStruct, v)
	}

	errs, err := validateStruct(rv)
	if err != nil {
		return err
	}

	if len(errs) > 0 {
		return errs
	}

	return nil
}

func validateStruct(rv reflect.Value) (ValidationErrors, error) {
	var errs ValidationErrors

	t := rv.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}

		tag, ok := field.Tag.Lookup("validate")
		if !ok || tag == "" {
			continue
		}

		rules, nested, err := parseTag(tag)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", field.Name, err)
		}

		fv := rv.Field(i)

		if nested {
			sub, err := validateNested(field.Name, fv)
			if err != nil {
				return nil, err
			}

			for _, e := range sub {
				errs = append(errs, ValidationError{Field: field.Name + "." + e.Field, Err: e.Err})
			}

			continue
		}

		verrs, err := validateValue(field.Name, fv, rules)
		if err != nil {
			return nil, err
		}

		errs = append(errs, verrs...)
	}

	return errs, nil
}

func validateNested(name string, fv reflect.Value) (ValidationErrors, error) {
	if fv.Kind() == reflect.Pointer && fv.IsNil() {
		return nil, nil
	}

	for fv.Kind() == reflect.Pointer {
		fv = fv.Elem()
	}

	if fv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: nested field %s is %s", ErrNotStruct, name, fv.Kind())
	}

	return validateStruct(fv)
}

func parseTag(tag string) (rules []string, nested bool, err error) {
	for _, rule := range strings.Split(tag, "|") {
		name := rule
		if i := strings.IndexByte(rule, ':'); i >= 0 {
			name = rule[:i]
		}

		switch name {
		case ruleLen, ruleRegexp, ruleIn, ruleMin, ruleMax:
			if !strings.Contains(rule, ":") {
				return nil, false, fmt.Errorf("%w: rule %q has no argument", ErrInvalidTag, rule)
			}

			rules = append(rules, rule)
		case ruleNested:
			nested = true
		default:
			return nil, false, fmt.Errorf("%w: unknown rule %q", ErrInvalidTag, rule)
		}
	}

	if nested && len(rules) > 0 {
		return nil, false, fmt.Errorf("%w: %s can not be combined with other rules", ErrInvalidTag, ruleNested)
	}

	return rules, nested, nil
}

func validateValue(name string, fv reflect.Value, rules []string) (ValidationErrors, error) {
	switch {
	case fv.Kind() == reflect.String:
		return applyStringRules(name, fv.String(), rules)
	case numberKinds[fv.Kind()]:
		return applyNumberRules(name, fv, rules)
	case fv.Kind() == reflect.Slice || fv.Kind() == reflect.Array:
		return validateSlice(name, fv, rules)
	default:
		return nil, fmt.Errorf("field %s: %w: %s", name, ErrUnsupportedField, fv.Kind())
	}
}

func validateSlice(name string, fv reflect.Value, rules []string) (ValidationErrors, error) {
	elemKind := fv.Type().Elem().Kind()
	if elemKind != reflect.String && !numberKinds[elemKind] {
		return nil, fmt.Errorf("field %s: %w: []%s", name, ErrUnsupportedField, elemKind)
	}

	var errs ValidationErrors

	for i := 0; i < fv.Len(); i++ {
		at := fmt.Sprintf("%s[%d]", name, i)

		var verrs ValidationErrors
		var err error

		if elemKind == reflect.String {
			verrs, err = applyStringRules(at, fv.Index(i).String(), rules)
		} else {
			verrs, err = applyNumberRules(at, fv.Index(i), rules)
		}

		if err != nil {
			return nil, err
		}

		errs = append(errs, verrs...)
	}

	return errs, nil
}

func applyStringRules(at, value string, rules []string) (ValidationErrors, error) {
	var errs ValidationErrors

	for _, rule := range rules {
		verr, err := validateString(at, value, rule)
		if err != nil {
			return nil, err
		}

		if verr != nil {
			errs = append(errs, *verr)
		}
	}

	return errs, nil
}

func applyNumberRules(at string, fv reflect.Value, rules []string) (ValidationErrors, error) {
	var errs ValidationErrors

	for _, rule := range rules {
		verr, err := validateNumber(at, fv, rule)
		if err != nil {
			return nil, err
		}

		if verr != nil {
			errs = append(errs, *verr)
		}
	}

	return errs, nil
}

func validateString(name, value, rule string) (*ValidationError, error) {
	ruleName, arg, _ := strings.Cut(rule, ":")

	switch ruleName {
	case ruleLen:
		want, err := strconv.Atoi(arg)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w: %q: %w", name, ErrInvalidTag, rule, err)
		}

		got := utf8.RuneCountInString(value)
		if got != want {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %d, want %d", ErrLen, got, want)}, nil
		}
	case ruleRegexp:
		re, err := regexp.Compile("^(?:" + arg + ")$")
		if err != nil {
			return nil, fmt.Errorf("field %s: %w: %q: %w", name, ErrInvalidTag, rule, err)
		}

		if !re.MatchString(value) {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %q does not match %q", ErrRegexp, value, arg)}, nil
		}
	case ruleIn:
		found := false
		for _, item := range strings.Split(arg, ",") {
			if item == value {
				found = true
				break
			}
		}

		if !found {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %q not in [%s]", ErrIn, value, arg)}, nil
		}
	default:
		return nil, fmt.Errorf("field %s: %w: rule %q is not applicable to strings", name, ErrInvalidTag, rule)
	}

	return nil, nil
}

func validateNumber(name string, fv reflect.Value, rule string) (*ValidationError, error) {
	ruleName, arg, _ := strings.Cut(rule, ":")

	switch ruleName {
	case ruleMin, ruleMax:
		bound, err := strconv.ParseInt(arg, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w: %q: %w", name, ErrInvalidTag, rule, err)
		}

		value, err := numberValue(fv)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w: %w", name, ErrUnsupportedField, err)
		}

		if ruleName == ruleMin && value < bound {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %d < %d", ErrMin, value, bound)}, nil
		}

		if ruleName == ruleMax && value > bound {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %d > %d", ErrMax, value, bound)}, nil
		}
	case ruleIn:
		value, err := numberValue(fv)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w: %w", name, ErrUnsupportedField, err)
		}

		found := false
		for _, item := range strings.Split(arg, ",") {
			bound, err := strconv.ParseInt(item, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("field %s: %w: %q: %w", name, ErrInvalidTag, rule, err)
			}

			if value == bound {
				found = true
				break
			}
		}

		if !found {
			return &ValidationError{Field: name, Err: fmt.Errorf("%w: %d not in [%s]", ErrIn, value, arg)}, nil
		}
	default:
		return nil, fmt.Errorf("field %s: %w: rule %q is not applicable to numbers", name, ErrInvalidTag, rule)
	}

	return nil, nil
}

func numberValue(fv reflect.Value) (int64, error) {
	switch {
	case fv.CanInt():
		return fv.Int(), nil
	case fv.CanUint():
		if fv.Uint() > math.MaxInt64 {
			return 0, fmt.Errorf("value of kind %s overflows int64", fv.Kind())
		}

		return int64(fv.Uint()), nil //nolint:gosec
	default:
		return 0, fmt.Errorf("kind %s is not a number", fv.Kind())
	}
}
