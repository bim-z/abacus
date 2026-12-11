package main

import (
	"github.com/bim-z/mathrock/cmd/abacus"
	"github.com/bim-z/mathrock/eastcape"
	"github.com/charmbracelet/fang"
)

func main() {
	abacus := abacus.Abacus()

	_ = fang.Execute(abacus.Context(), abacus, fang.WithColorSchemeFunc(eastcape.Use(abacus)))
}
