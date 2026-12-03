package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/aliae/src/shell"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigFoldedTemplateValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliae.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`alias:
  - name: folded
    value: >
      echo one
      two
  - name: stripped
    value: >-
      echo three
      four
`), 0o600))

	config, err := LoadConfig(path)
	require.NoError(t, err)
	require.Len(t, config.Aliae, 2)
	assert.Equal(t, shell.Template("echo one two\n"), config.Aliae[0].Value)
	assert.Equal(t, shell.Template("echo three four"), config.Aliae[1].Value)
}

func TestUnmarshalStrings(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "standard string", input: "test", expected: "test"},
		{
			name:     "folded block scalar",
			expected: "one two three",
			input: `>
      one
	  two
	  three`,
		},
		{
			name:     "folded block scalar, multiple >",
			expected: "one two > three",
			input: `>
      one
	  two >
	  three`,
		},
		{
			name: "literal block scalar",
			expected: `one
two`,
			input: `|
      one
      two`,
		},
	}

	for _, tc := range tests {
		var result string
		_ = stringUmarshaler(&result, []byte(tc.input))
		assert.Equal(t, tc.expected, result)
	}
}
