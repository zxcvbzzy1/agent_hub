package file

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanName(t *testing.T) {
	assert.Equal(t, "_.._etc_passwd", CleanName("../../etc/passwd"))
	assert.Equal(t, "file.bin", CleanName(" .. "))
	assert.Equal(t, "a_b.txt", CleanName("a\nb.txt"))
	long := CleanName(strings.Repeat("文", 100))
	assert.LessOrEqual(t, len(long), maxNameBytes)
	assert.NotContains(t, long, "\uFFFD")
}
