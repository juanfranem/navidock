package aemet

import _ "embed" // the municipality list is part of the binary

//go:embed municipalities.tsv
var municipalities []byte

// MunicipalitiesTSV returns the embedded list of Spanish municipalities
// (INE code and name, preceded by the province names); see README.md for the
// format and its source. The caller must not modify it.
func MunicipalitiesTSV() []byte { return municipalities }
