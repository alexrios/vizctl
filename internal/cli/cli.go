// Package cli provides lightweight flag scanning helpers shared by vizctl
// subcommands. It preserves interleaved positional arguments, repeated flags,
// "--flag=value" and "--flag value" syntax, and "--" end-of-flags markers.
package cli

import (
	"fmt"
	"strconv"
	"strings"
)

// Scanner iterates over CLI args while supporting "--flag=value" and "--flag value".
type Scanner struct {
	args      []string
	idx       int
	flagsDone bool
	name      string
	val       string
	hasEq     bool
}

// NewScanner returns a Scanner over args.
func NewScanner(args []string) *Scanner {
	return &Scanner{args: args, idx: -1}
}

// Next advances to the next argument. It returns false when exhausted.
func (s *Scanner) Next() bool {
	s.idx++
	if s.idx >= len(s.args) {
		return false
	}
	arg := s.args[s.idx]
	s.name, s.val, s.hasEq = arg, "", false
	if !s.flagsDone && arg == "--" {
		s.flagsDone = true
		return s.Next()
	}
	if !s.flagsDone && strings.HasPrefix(arg, "-") && arg != "-" {
		s.name, s.val, s.hasEq = strings.Cut(arg, "=")
	}
	return true
}

// IsFlag reports whether the current token is a flag (before "--" and not "-").
func (s *Scanner) IsFlag() bool {
	return !s.flagsDone && strings.HasPrefix(s.args[s.idx], "-") && s.args[s.idx] != "-"
}

// Name returns the flag name (without "=value") or the full positional argument.
func (s *Scanner) Name() string { return s.name }

// Raw returns the unmodified current token.
func (s *Scanner) Raw() string { return s.args[s.idx] }

// Value consumes and returns the flag value, either from "--flag=val" or the next arg.
func (s *Scanner) Value() (string, error) {
	if s.hasEq {
		return s.val, nil
	}
	if s.idx+1 >= len(s.args) {
		return "", fmt.Errorf("flag %s requires a value", s.name)
	}
	s.idx++
	return s.args[s.idx], nil
}

// NonEmptyValue is like Value but rejects an empty "--flag=" value.
func (s *Scanner) NonEmptyValue() (string, error) {
	v, err := s.Value()
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", fmt.Errorf("flag %s requires a value", s.name)
	}
	return v, nil
}

// Bool parses an optional "=bool" suffix; bare "--flag" returns true.
func (s *Scanner) Bool() (bool, error) {
	if !s.hasEq {
		return true, nil
	}
	b, err := strconv.ParseBool(s.val)
	if err != nil {
		return false, fmt.Errorf("invalid value for %s: %q", s.name, s.val)
	}
	return b, nil
}
