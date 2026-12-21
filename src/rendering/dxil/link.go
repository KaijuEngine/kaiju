// Copyright (c) 2015-present Brent Farris. MIT License.

package dxil

import (
	"bytes"
	"fmt"
	"regexp"
)

var (
	vsOutput = regexp.MustCompile(`(?s)struct SPIRV_Cross_Output\s*\{([^}]*)\};`)
	psInput  = regexp.MustCompile(`(?s)struct SPIRV_Cross_Input\s*\{([^}]*)\};`)
	varying  = regexp.MustCompile(`(?m)^([^\n:;]*\s)\w+(.* : TEXCOORD([0-9]+);)$`)
)

// D3D links stages by packed signature slots as well as semantic names.
// A fragment optimized to consume TEXCOORD0 and TEXCOORD3 still needs
// TEXCOORD1/2 declarations with the producer's types and interpolation.
// Keep built-ins after the user varyings in SPIRV-Cross's original order.
func linkFragment(ps, vs []byte) ([]byte, error) {
	input := psInput.FindSubmatchIndex(ps)
	if input == nil {
		return ps, nil // no fragment inputs
	}
	body := ps[input[2]:input[3]]
	fields := make(map[string][]byte)
	for _, row := range varying.FindAllSubmatch(body, -1) {
		fields[string(row[3])] = row[0]
	}
	output := vsOutput.FindSubmatch(vs)
	if output == nil {
		return nil, fmt.Errorf("DXIL: missing vertex output signature")
	}
	var linked bytes.Buffer
	linked.Write(ps[:input[2]])
	for _, row := range varying.FindAllSubmatch(output[1], -1) {
		linked.WriteByte('\n')
		location := string(row[3])
		if field, ok := fields[location]; ok {
			linked.Write(field)
			delete(fields, location)
		} else {
			fmt.Fprintf(&linked, "%skaijuUnused%s%s", row[1], location, row[2])
		}
	}
	for location := range fields {
		return nil, fmt.Errorf("DXIL: missing vertex output for TEXCOORD%s", location)
	}
	linked.Write(varying.ReplaceAll(body, nil))
	linked.Write(ps[input[3]:])
	return linked.Bytes(), nil
}
