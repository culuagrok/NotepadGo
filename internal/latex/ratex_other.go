//go:build !(windows && amd64)

package latex

func drawRaTeX(string, bool) (Math, error) { return Math{}, errNoRaTeX }
