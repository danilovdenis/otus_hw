package hw10programoptimization

import (
	"bufio"
	"bytes"
	"io"
	"strings"

	"github.com/buger/jsonparser" //nolint:depguard
)

type DomainStat map[string]int

func GetDomainStat(r io.Reader, domain string) (DomainStat, error) {
	suffix := "." + strings.ToLower(domain)

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)

	result := make(DomainStat)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		email, dataType, _, err := jsonparser.Get(line, "Email")
		if err != nil || dataType != jsonparser.String {
			continue
		}

		email = bytes.TrimSpace(email)
		if len(email) == 0 {
			continue
		}

		index := bytes.IndexByte(email, '@')
		if index == -1 {
			continue
		}

		domainPart := email[index+1:]
		for i := 0; i < len(domainPart); i++ {
			if domainPart[i] >= 'A' && domainPart[i] <= 'Z' {
				domainPart[i] += 32
			}
		}

		if strings.HasSuffix(string(domainPart), suffix) {
			result[string(domainPart)]++
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return result, nil
}
