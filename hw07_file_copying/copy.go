package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/cheggaaa/pb/v3" //nolint:depguard
)

const progressRefreshRate = 100 * time.Millisecond

const progressTemplate = `{{counters . }} {{bar . }} {{percent . "%.02f%%"}}`

var (
	ErrUnsupportedFile       = errors.New("unsupported file")
	ErrOffsetExceedsFileSize = errors.New("offset exceeds file size")
	ErrInvalidArguments      = errors.New("invalid arguments")
	ErrSameFile              = errors.New("source and destination are the same file")
)

func Copy(fromPath, toPath string, offset, limit int64) error {
	return copyWithProgress(fromPath, toPath, offset, limit, os.Stderr)
}

func copyWithProgress(fromPath, toPath string, offset, limit int64, progressOut io.Writer) error {
	if fromPath == "" || toPath == "" {
		return fmt.Errorf("%w: both -from and -to paths must be set", ErrInvalidArguments)
	}

	if offset < 0 || limit < 0 {
		return fmt.Errorf("%w: offset and limit must not be negative", ErrInvalidArguments)
	}

	src, err := os.Open(fromPath)
	if err != nil {
		return err
	}

	defer func() {
		_ = src.Close()
	}()

	info, err := src.Stat()
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s is not a regular file", ErrUnsupportedFile, fromPath)
	}

	size := info.Size()
	if offset > size {
		return fmt.Errorf("%w: offset %d, file size %d", ErrOffsetExceedsFileSize, offset, size)
	}

	if toStat, statErr := os.Stat(toPath); statErr == nil && os.SameFile(info, toStat) {
		return fmt.Errorf("%w: %q", ErrSameFile, fromPath)
	}

	total := size - offset
	if limit > 0 && limit < total {
		total = limit
	}

	dst, err := os.OpenFile(toPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	copyErr := func() error {
		if _, err := src.Seek(offset, io.SeekStart); err != nil {
			return err
		}

		return copyStream(dst, src, total, progressOut)
	}()

	closeErr := dst.Close()

	if copyErr != nil {
		return copyErr
	}

	return closeErr
}

func copyStream(dst io.Writer, src io.Reader, n int64, progressOut io.Writer) error {
	if n == 0 {
		return nil
	}

	bar := pb.New64(n).
		Set(pb.Bytes, true).
		SetWriter(progressOut).
		SetRefreshRate(progressRefreshRate).
		SetTemplateString(progressTemplate).
		Start()
	defer bar.Finish()

	_, err := io.CopyN(dst, bar.NewProxyReader(src), n)
	if errors.Is(err, io.EOF) {
		return nil
	}

	return err
}
