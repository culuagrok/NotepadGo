package latex

import (
	"regexp"
	"slices"
)

// Macros a formula defines are for the formulas after it too. Only MathJax
// keeps them, so it draws the formulas that define or use one.
var (
	defined    []string            // the formulas that define macros, in order
	macroNames = map[string]bool{} // the macros they define, without the \
)

// macrosMost is how many formulas that define macros are kept.
const macrosMost = 200

var (
	definition = regexp.MustCompile(`\\(?:(?:re)?newcommand|providecommand|DeclareMathOperator|DeclarePairedDelimiter(?:X|XPP)?|(?:re)?newenvironment|definecolor|def|let)(?:[^a-zA-Z]|$)`)
	macroName  = regexp.MustCompile(`\\(?:(?:re)?newcommand|providecommand|DeclareMathOperator|DeclarePairedDelimiter(?:X|XPP)?|def|let)\s*\*?\s*\{?\s*\\([a-zA-Z]+|.)`)
	command    = regexp.MustCompile(`\\([a-zA-Z]+|.)`)
)

// hasMacros tells whether tex defines a macro or uses one defined before.
func hasMacros(tex string) bool {
	if definition.MatchString(tex) {
		return true
	}
	if len(macroNames) == 0 {
		return false
	}
	for _, m := range command.FindAllStringSubmatch(tex, -1) {
		if macroNames[m[1]] {
			return true
		}
	}
	return false
}

// keepMacros remembers tex if it defines macros, for MathJax to know them
// when loaded again.
func keepMacros(tex string) {
	if !definition.MatchString(tex) {
		return
	}
	defined = append(slices.DeleteFunc(defined, func(d string) bool { return d == tex }), tex)
	if len(defined) > macrosMost {
		defined = slices.Delete(defined, 0, len(defined)-macrosMost)
	}
	for _, m := range macroName.FindAllStringSubmatch(tex, -1) {
		macroNames[m[1]] = true
	}
}
