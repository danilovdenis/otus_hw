//go:build !bench
// +build !bench

package hw10programoptimization

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetDomainStat(t *testing.T) {
	data := `{"Id":1,"Name":"Howard Mendoza","Username":"0Oliver","Email":"aliquid_qui_ea@Browsedrive.gov","Phone":"6-866-899-36-79","Password":"InAQJvsq","Address":"Blackbird Place 25"}
{"Id":2,"Name":"Jesse Vasquez","Username":"qRichardson","Email":"mLynch@broWsecat.com","Phone":"9-373-949-64-00","Password":"SiZLeNSGn","Address":"Fulton Hill 80"}
{"Id":3,"Name":"Clarence Olson","Username":"RachelAdams","Email":"RoseSmith@Browsecat.com","Phone":"988-48-97","Password":"71kuz3gA5w","Address":"Monterey Park 39"}
{"Id":4,"Name":"Gregory Reid","Username":"tButler","Email":"5Moore@Teklist.net","Phone":"520-04-16","Password":"r639qLNu","Address":"Sunfield Park 20"}
{"Id":5,"Name":"Janice Rose","Username":"KeithHart","Email":"nulla@Linktype.com","Phone":"146-91-01","Password":"acSBF5","Address":"Russell Trail 61"}`

	t.Run("find 'com'", func(t *testing.T) {
		result, err := GetDomainStat(bytes.NewBufferString(data), "com")
		require.NoError(t, err)
		require.Equal(t, DomainStat{
			"browsecat.com": 2,
			"linktype.com":  1,
		}, result)
	})

	t.Run("find 'gov'", func(t *testing.T) {
		result, err := GetDomainStat(bytes.NewBufferString(data), "gov")
		require.NoError(t, err)
		require.Equal(t, DomainStat{"browsedrive.gov": 1}, result)
	})

	t.Run("find 'unknown'", func(t *testing.T) {
		result, err := GetDomainStat(bytes.NewBufferString(data), "unknown")
		require.NoError(t, err)
		require.Equal(t, DomainStat{}, result)
	})
}

func TestGetDomainStatMixedCaseAndSubdomains(t *testing.T) {
	data := `{"Id":1,"Email":"user@Example.biz"}
{"Id":2,"Email":"other@EXAMPLE.biz"}
{"Id":3,"Email":"third@sub.example.biz"}
{"Id":4,"Email":"skip@other.com"}
{"Id":5,"Email":"first.last@dot.biz"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "biz")
	require.NoError(t, err)
	require.Equal(t, DomainStat{
		"example.biz":     2,
		"sub.example.biz": 1,
		"dot.biz":         1,
	}, result)
}

func TestGetDomainStatIgnoresUnknownFields(t *testing.T) {
	data := `{"Id":1,"Name":"John","Nested":{"Deep":[{"a":1}]},"Email":"a@one.biz","Phone":"1-2-3"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "biz")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"one.biz": 1}, result)
}

func TestGetDomainStatEmptyInput(t *testing.T) {
	result, err := GetDomainStat(bytes.NewBufferString(""), "biz")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, DomainStat{}, result)
}

func TestGetDomainStatMultipleAtSigns(t *testing.T) {
	data := `{"Email":"a@b@x.com"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "com")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"b@x.com": 1}, result)
}

func TestGetDomainStatNullEmail(t *testing.T) {
	data := `{"Id":1,"Email":null}
{"Email":"g@x.com"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "com")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"x.com": 1}, result)
}

func TestGetDomainStatEscapedEmail(t *testing.T) {
	data := `{"Email":"we\"ird@site.com"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "com")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"site.com": 1}, result)
}

func TestGetDomainStatSpacesInJSON(t *testing.T) {
	data := `{"Email" : "ws@site.com"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "com")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"site.com": 1}, result)
}

func TestGetDomainStatEmptyEmail(t *testing.T) {
	data := `{"Email":""}
{"Email":"ok@site.com"}`

	result, err := GetDomainStat(bytes.NewBufferString(data), "com")
	require.NoError(t, err)
	require.Equal(t, DomainStat{"site.com": 1}, result)
}
