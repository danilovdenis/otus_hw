package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testInput   = "testdata/input.txt"
	testdataDir = "testdata"
)

func TestCopy(t *testing.T) {
	tests := []struct {
		name       string
		offset     int64
		limit      int64
		goldenFile string
	}{
		{"whole file", 0, 0, "out_offset0_limit0.txt"},
		{"limit smaller than file", 0, 10, "out_offset0_limit10.txt"},
		{"limit in the middle", 0, 1000, "out_offset0_limit1000.txt"},
		{"limit greater than file", 0, 10000, "out_offset0_limit10000.txt"},
		{"offset with limit", 100, 1000, "out_offset100_limit1000.txt"},
		{"offset near EOF", 6000, 1000, "out_offset6000_limit1000.txt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toPath := filepath.Join(t.TempDir(), "out.txt")

			require.NoError(t, copyWithProgress(testInput, toPath, tt.offset, tt.limit, io.Discard))

			got, err := os.ReadFile(toPath)
			require.NoError(t, err)

			want, err := os.ReadFile(filepath.Join(testdataDir, tt.goldenFile))
			require.NoError(t, err)

			assert.Equal(t, want, got)
		})
	}
}

func TestCopyOffsetEqualsFileSize(t *testing.T) {
	info, err := os.Stat(testInput)
	require.NoError(t, err)

	toPath := filepath.Join(t.TempDir(), "out.txt")

	require.NoError(t, copyWithProgress(testInput, toPath, info.Size(), 0, io.Discard))

	got, err := os.ReadFile(toPath)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestCopyOverwritesExistingTarget(t *testing.T) {
	dir := t.TempDir()
	toPath := filepath.Join(dir, "out.txt")

	require.NoError(t, os.WriteFile(toPath, []byte("some longer previous content"), 0o644))
	require.NoError(t, copyWithProgress(testInput, toPath, 0, 4, io.Discard))

	got, err := os.ReadFile(toPath)
	require.NoError(t, err)
	assert.Equal(t, []byte("Go\nD"), got)
}

func TestCopyEmptySource(t *testing.T) {
	dir := t.TempDir()

	fromPath := filepath.Join(dir, "empty.txt")
	require.NoError(t, os.WriteFile(fromPath, nil, 0o644))

	toPath := filepath.Join(dir, "out.txt")

	require.NoError(t, copyWithProgress(fromPath, toPath, 0, 0, io.Discard))

	got, err := os.ReadFile(toPath)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestCopyErrors(t *testing.T) {
	dir := t.TempDir()

	subDir := filepath.Join(dir, "dir")
	require.NoError(t, os.Mkdir(subDir, 0o755))

	missingFile := filepath.Join(dir, "missing.txt")

	srcFile := filepath.Join(dir, "src.txt")
	require.NoError(t, os.WriteFile(srcFile, []byte("0123456789"), 0o644))

	srcLink := filepath.Join(dir, "src-link.txt")
	require.NoError(t, os.Link(srcFile, srcLink))

	srcAlias := filepath.Join(dir, "src-alias.txt")
	require.NoError(t, os.Symlink(srcFile, srcAlias))

	out := func() string {
		return filepath.Join(dir, "out.txt")
	}

	tests := []struct {
		name      string
		from      string
		to        string
		offset    int64
		limit     int64
		targetErr error
	}{
		{
			name:      "empty from path",
			from:      "",
			to:        out(),
			targetErr: ErrInvalidArguments,
		},
		{
			name:      "empty to path",
			from:      testInput,
			to:        "",
			targetErr: ErrInvalidArguments,
		},
		{
			name:      "negative offset",
			from:      testInput,
			to:        out(),
			offset:    -1,
			targetErr: ErrInvalidArguments,
		},
		{
			name:      "negative limit",
			from:      testInput,
			to:        out(),
			limit:     -1,
			targetErr: ErrInvalidArguments,
		},
		{
			name:      "offset exceeds file size",
			from:      testInput,
			to:        out(),
			offset:    1_000_000,
			targetErr: ErrOffsetExceedsFileSize,
		},
		{
			name:      "source does not exist",
			from:      missingFile,
			to:        out(),
			targetErr: nil,
		},
		{
			name:      "source is a directory",
			from:      subDir,
			to:        out(),
			targetErr: ErrUnsupportedFile,
		},
		{
			name:      "target is a directory",
			from:      testInput,
			to:        subDir,
			targetErr: nil,
		},
		{
			name:      "source and destination are the same file",
			from:      srcFile,
			to:        srcFile,
			targetErr: ErrSameFile,
		},
		{
			name:      "hard link destination",
			from:      srcFile,
			to:        srcLink,
			targetErr: ErrSameFile,
		},
		{
			name:      "symlinked destination",
			from:      srcFile,
			to:        srcAlias,
			targetErr: ErrSameFile,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := copyWithProgress(tt.from, tt.to, tt.offset, tt.limit, io.Discard)
			require.Error(t, err)

			if tt.targetErr != nil {
				assert.ErrorIs(t, err, tt.targetErr)
			}
		})
	}
}

func TestCopySameFileKeepsSourceIntact(t *testing.T) {
	srcFile := filepath.Join(t.TempDir(), "src.txt")

	content := []byte("do not truncate me")
	require.NoError(t, os.WriteFile(srcFile, content, 0o644))

	err := copyWithProgress(srcFile, srcFile, 0, 0, io.Discard)
	require.ErrorIs(t, err, ErrSameFile)

	got, err := os.ReadFile(srcFile)
	require.NoError(t, err)
	assert.Equal(t, content, got)
}

func TestCopyStream(t *testing.T) {
	data := []byte("0123456789abcdef")

	tests := []struct {
		name string
		n    int64
		want []byte
	}{
		{"zero bytes", 0, nil},
		{"partial copy", 5, data[:5]},
		{"exact size", int64(len(data)), data},
		{"more than available", int64(len(data)) + 100, data},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dst bytes.Buffer

			require.NoError(t, copyStream(&dst, bytes.NewReader(data), tt.n, io.Discard))
			assert.Equal(t, tt.want, dst.Bytes())
		})
	}
}

func TestCopyStreamReadError(t *testing.T) {
	failing := io.MultiReader(bytes.NewReader([]byte("abc")), errReader{})

	var dst bytes.Buffer

	err := copyStream(&dst, failing, 100, io.Discard)
	require.Error(t, err)
	assert.Equal(t, []byte("abc"), dst.Bytes())
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestCopyProgressOutput(t *testing.T) {
	var out bytes.Buffer

	toPath := filepath.Join(t.TempDir(), "out.txt")

	require.NoError(t, copyWithProgress(testInput, toPath, 0, 0, &out))

	assert.Contains(t, out.String(), "100.00%")
	assert.Contains(t, out.String(), "6.46 KiB")
}
