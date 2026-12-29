package workspace

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/domain/fault"
)

func TestValidateImport(t *testing.T) {
	assert.NoError(t, ValidateImport([]ImportFile{{Path: "src/a.go"}, {Path: ".env.example"}}))
	for _, path := range []string{"", "/a", "../a", "a/../b", "a//b", "a/", `a\b`, "C:/a", "a\x00"} {
		assert.True(t, fault.Is(ValidateImport([]ImportFile{{Path: path}}), fault.KindInvalid), path)
	}
	assert.Error(t, ValidateImport(nil))
	assert.Error(t, ValidateImport([]ImportFile{{Path: "a"}, {Path: "a"}}))
	large := ImportFile{Path: "a", Size: ImportLimits.FileBytes + 1}
	assert.True(t, fault.Is(ValidateImport([]ImportFile{large}), fault.KindTooLarge))
}
