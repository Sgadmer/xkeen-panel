package cardcontroller

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"os"
	"strings"
	"unicode/utf8"
)

// Bound both the input and the retained index. A non-matching category is
// never materialised. No name is resolved here or included in an error.
const (
	directGeoFileLimit = 64 << 20
	directGeoItemLimit = 64 << 10
	directGeoNameLimit = 100000
	directGeoByteLimit = 2 << 20
)

var errDirectGeoSite = errors.New("категория GeoSite отсутствует, повреждена или слишком велика")

// GeoSiteList.entry, GeoSite.country_code and GeoSite.domain all use the
// length-delimited wire type. Account for the whole field within its parent
// before converting the wire length to int, including on 32-bit routers.
func directGeoHeader(r *bufio.Reader, left *int) (byte, int, error) {
	head, err := r.Peek(min(*left, 1+binary.MaxVarintLen64))
	if err != nil || len(head) < 2 {
		return 0, 0, errDirectGeoSite
	}
	tag := head[0]
	size, n := binary.Uvarint(head[1:])
	if n <= 0 || size > uint64(*left-n-1) {
		return 0, 0, errDirectGeoSite
	}
	*left -= 1 + n + int(size)
	_, err = r.Discard(1 + n)
	if err != nil {
		return 0, 0, errDirectGeoSite
	}
	return tag, int(size), nil
}

// Domain.type defaults to Plain (keyword). Never reinterpret keywords,
// regular expressions or an unknown enum value as a DNS suffix.
func directGeoDomain(raw []byte) (uint64, []byte, error) {
	var kind uint64
	var value []byte
	hasType := false
	for len(raw) > 0 {
		tag := raw[0]
		n, used := binary.Uvarint(raw[1:])
		if used <= 0 {
			return 0, nil, errDirectGeoSite
		}
		raw = raw[1+used:]
		switch tag {
		case 8:
			if hasType {
				return 0, nil, errDirectGeoSite
			}
			kind, hasType = n, true
		case 18, 26: // value or an attribute. No attribute filter is requested.
			if n > uint64(len(raw)) {
				return 0, nil, errDirectGeoSite
			}
			if tag == 18 {
				if value != nil || n == 0 || !utf8.Valid(raw[:n]) {
					return 0, nil, errDirectGeoSite
				}
				value = raw[:n]
			}
			raw = raw[n:]
		default:
			return 0, nil, errDirectGeoSite
		}
	}
	if value == nil {
		return 0, nil, errDirectGeoSite
	}
	return kind, value, nil
}

func directGeoName(s string) string {
	if len(s) > 254 {
		return ""
	}
	s = strings.TrimSuffix(s, ".")
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return ""
		}
	}
	s = strings.ToLower(s)
	if !validServiceDomain(s) {
		return ""
	}
	if s[len(s)-1] >= '0' && s[len(s)-1] <= '9' {
		if _, err := netip.ParseAddr(s); err == nil {
			return ""
		}
	}
	return s
}

// Scan the outer list once and revisit just the requested section. Field
// order is not significant in protobuf, including domains before the code.
func loadDirectGeoSite(path string, category string) (func(string) bool, error) {
	if !strings.EqualFold(category, "category-ru") && !strings.EqualFold(category, "private") {
		return nil, errDirectGeoSite
	}
	return readGeoNames(path, category)
}

func readGeoNames(path, category string) (func(string) bool, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > directGeoFileLimit {
		return nil, errDirectGeoSite
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errDirectGeoSite
	}
	defer file.Close()
	r := bufio.NewReaderSize(file, directGeoItemLimit)
	var offset int64
	var size int
	for left := int(st.Size()); left > 0; {
		tag, n, err := directGeoHeader(r, &left)
		if err != nil || tag != 10 || n == 0 {
			return nil, errDirectGeoSite
		}
		code := ""
		hasDomain := false
		for remain := n; remain > 0; {
			field, length, err := directGeoHeader(r, &remain)
			if err != nil || length == 0 || length > directGeoItemLimit {
				return nil, errDirectGeoSite
			}
			switch field {
			case 10:
				if code != "" || length > 255 {
					return nil, errDirectGeoSite
				}
				v, err := r.Peek(length)
				if err != nil || !utf8.Valid(v) {
					return nil, errDirectGeoSite
				}
				code = string(v)
			case 18:
				v, err := r.Peek(length)
				if err != nil {
					return nil, errDirectGeoSite
				}
				if _, _, err := directGeoDomain(v); err != nil {
					return nil, err
				}
				hasDomain = true
			default:
				return nil, errDirectGeoSite
			}
			if _, err = r.Discard(length); err != nil {
				return nil, errDirectGeoSite
			}
		}
		if code == "" {
			return nil, errDirectGeoSite
		}
		if strings.EqualFold(code, category) {
			if size != 0 || !hasDomain {
				return nil, errDirectGeoSite
			}
			offset, size = st.Size()-int64(left+n), n
		}
	}
	if size == 0 {
		return nil, errDirectGeoSite
	}
	r.Reset(io.NewSectionReader(file, offset, int64(size)))
	names := map[string]bool{} // true includes subdomains
	budget := directGeoByteLimit
	for left := size; left > 0; {
		field, length, err := directGeoHeader(r, &left)
		if err != nil || length == 0 || length > directGeoItemLimit {
			return nil, errDirectGeoSite
		}
		item, err := r.Peek(length)
		if err != nil {
			return nil, errDirectGeoSite
		}
		if field == 10 {
			if !strings.EqualFold(string(item), category) {
				return nil, errDirectGeoSite
			}
		} else if field == 18 {
			kind, value, err := directGeoDomain(item)
			if err != nil {
				return nil, err
			}
			if kind == 2 || kind == 3 {
				// Private lists can contain IP literals. They are not DNS names
				// and must never become suffixes for a different query.
				raw := string(value)
				if _, err := netip.ParseAddr(raw); err == nil {
					_, _ = r.Discard(length)
					continue
				}
				name := directGeoName(raw)
				if name == "" {
					return nil, errDirectGeoSite
				}
				budget -= len(name)
				if budget < 0 || len(names) >= directGeoNameLimit {
					return nil, errDirectGeoSite
				}
				names[name] = names[name] || kind == 2
			}
		} else {
			return nil, errDirectGeoSite
		}
		_, _ = r.Discard(length)
	}
	if after, err := file.Stat(); err != nil || !os.SameFile(st, after) || st.Size() != after.Size() || !st.ModTime().Equal(after.ModTime()) {
		return nil, errDirectGeoSite
	}
	return func(host string) bool {
		name := directGeoName(host)
		if _, ok := names[name]; ok {
			return true
		}
		for {
			_, tail, ok := strings.Cut(name, ".")
			if !ok {
				return false
			}
			if names[tail] {
				return true
			}
			name = tail
		}
	}, nil
}
