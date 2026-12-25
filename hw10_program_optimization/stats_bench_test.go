//go:build bench
// +build bench

package hw10programoptimization

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// go test -tags bench -run '^$' -bench BenchmarkGetDomainStat -benchmem -count=10 .
func readUsersData(b *testing.B) []byte {
	b.Helper()

	r, err := zip.OpenReader("testdata/users.dat.zip")
	require.NoError(b, err)
	defer r.Close()

	require.Equal(b, 1, len(r.File))

	f, err := r.File[0].Open()
	require.NoError(b, err)

	data, err := io.ReadAll(f)
	require.NoError(b, err)

	return data
}

func BenchmarkGetDomainStat(b *testing.B) {
	b.ReportAllocs()

	data := readUsersData(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stat, err := GetDomainStat(bytes.NewReader(data), "biz")
		require.NoError(b, err)
		require.Equal(b, expectedBizStat, stat)
	}
}

func BenchmarkGetDomainStat_Baseline(b *testing.B) {
	b.ReportAllocs()

	data := readUsersData(b)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stat, err := getDomainStatBaseline(bytes.NewReader(data), "biz")
		require.NoError(b, err)
		require.Equal(b, expectedBizStat, stat)
	}
}

type baselineUser struct {
	Email string
}

func getDomainStatBaseline(r io.Reader, domain string) (DomainStat, error) {
	suffix := "." + domain

	result := make(DomainStat)

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	for scanner.Scan() {
		var u baselineUser
		if err := json.Unmarshal(scanner.Bytes(), &u); err != nil {
			return nil, fmt.Errorf("unmarshal user: %w", err)
		}

		if !strings.Contains(u.Email, suffix) {
			continue
		}

		at := strings.IndexByte(u.Email, '@')
		if at < 0 {
			continue
		}

		result[strings.ToLower(u.Email[at+1:])]++
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan users: %w", err)
	}
	return result, nil
}
