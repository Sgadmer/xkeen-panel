package cardcontroller

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func directGeoBytes(tag byte, pieces ...[]byte) []byte {
	data := bytes.Join(pieces, nil)
	return append(binary.AppendUvarint([]byte{tag}, uint64(len(data))), data...)
}

func directGeoFixture(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "GeoSite.dat")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDirectGeoSiteNames(t *testing.T) {
	code := func(s string) []byte { return directGeoBytes(10, []byte(s)) }
	value := func(s string) []byte { return directGeoBytes(18, []byte(s)) }
	domain := func(k byte, s string) []byte { return directGeoBytes(18, []byte{8, k}, value(s)) }
	ru := directGeoBytes(10,
		domain(3, "exact.test"), domain(2, "sub.TEST"), domain(3, "sub.test"),
		domain(1, ".*"), domain(0, "substring.test"), directGeoBytes(18, value("implicit.test")),
		directGeoBytes(18, value("tagged.test"), directGeoBytes(26, code("attr")), []byte{8, 3}),
		code("CATEGORY-RU"))
	private := directGeoBytes(10, code("PRIVATE"), domain(2, "home.arpa"), domain(3, "localhost"), domain(2, "127.0.0.1"), domain(3, "::1"))
	unrelated := directGeoBytes(10, code("another"), bytes.Repeat(domain(2, "unrelated.test"), 5000))
	path := directGeoFixture(t, bytes.Join([][]byte{unrelated, ru, private}, nil))
	match, err := loadDirectGeoSite(path, "category-ru")
	if err != nil {
		t.Fatal(err)
	}
	local, err := loadDirectGeoSite(path, "Private")
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"exact.test", "EXACT.test.", "sub.test", "a.b.sub.Test.", "tagged.test"} {
		if !match(host) || local(host) {
			t.Errorf("missed or ambiguous match %q", host)
		}
	}
	for _, host := range []string{"localhost", "printer.HOME.arpa."} {
		if !local(host) || match(host) {
			t.Errorf("wrong private match %q", host)
		}
	}
	for _, host := range []string{"", "a.exact.test", "prefixsub.test", "sub.test.evil", "sub.test..", ".sub.test", "a..sub.test", "*.sub.test", "sub.test:443", "x.localhost", "unrelated.test", "substring.test", "implicit.test", "a.tagged.test", "bad\n.sub.test", strings.Repeat("x", 64) + ".sub.test", "127.0.0.1", "x.127.0.0.1", "::1"} {
		if match(host) || local(host) {
			t.Errorf("unexpected match %q", host)
		}
	}
	for _, category := range []string{"", "another", "private@tag", "private,category-ru", " private"} {
		if fn, err := loadDirectGeoSite(path, category); fn != nil || err == nil {
			t.Fatal("unapproved category", category)
		}
	}
}

func TestDirectGeoSiteInvalid(t *testing.T) {
	tag := directGeoBytes(10, []byte("private"))
	name := directGeoBytes(18, []byte("local.test"))
	section := func(domain ...[]byte) []byte { return directGeoBytes(10, tag, directGeoBytes(18, domain...)) }
	normal := section([]byte{8, 2}, name)
	for key, data := range map[string][]byte{
		"empty category":                   directGeoBytes(10, tag),
		"broken other section":             append(bytes.Clone(normal), directGeoBytes(10, directGeoBytes(10, []byte("other")), directGeoBytes(18, []byte{8, 128}))...),
		"empty":                            nil,
		"truncated":                        normal[:len(normal)-1],
		"broken tail":                      append(bytes.Clone(normal), 10, 128),
		"overflow":                         binary.AppendUvarint([]byte{10}, ^uint64(0)),
		"wrong tag":                        directGeoBytes(18, tag),
		"repeated section":                 bytes.Repeat(normal, 2),
		"missing section":                  directGeoBytes(10, directGeoBytes(10, []byte("other"))),
		"duplicate code":                   directGeoBytes(10, tag, tag),
		"no value":                         section([]byte{8, 3}),
		"duplicate value":                  section(name, name),
		"duplicate type":                   section([]byte{8, 3, 8, 2}, name),
		"bad length":                       section([]byte{8, 3, 18, 128}),
		"long field":                       section([]byte{8, 2}, directGeoBytes(18, make([]byte, directGeoItemLimit))),
		"wildcard":                         section([]byte{8, 2}, directGeoBytes(18, []byte("*.invalid"))),
		"file truncated after a valid row": append(bytes.Clone(normal), 10, 9, 10, 7, 1),
	} {
		t.Run(key, func(t *testing.T) {
			if fn, err := loadDirectGeoSite(directGeoFixture(t, data), "private"); fn != nil || err == nil {
				t.Fatal("accepted invalid GeoSite")
			}
		})
	}
	if fn, err := loadDirectGeoSite(filepath.Join(t.TempDir(), "missing.dat"), "private"); fn != nil || err == nil {
		t.Fatal("missing file")
	}
}
