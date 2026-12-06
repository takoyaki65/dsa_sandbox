package main

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestStructLiterals(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), analyzer, "fixtures")
}
