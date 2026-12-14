// Package storeorigin names the official catalogue independently of the
// application repository used for binary updates.
package storeorigin

import (
	"cmp"
	"strconv"
	"strings"
)

const (
	ID         = "ryostore"
	LegacyID   = "ryostore-revamped"
	repository = "https://raw.githubusercontent.com/Ryoku-dev/ryostore"
	Base       = repository + "/main"
	// UnstableBase is where every addition is tried before it reaches Base.
	UnstableBase = repository + "/unstable-dev"
	OldBase      = repository + "/old"
)

// BaseURL redirects only the former official main branch. GitHub treats
// owner and repository names as case insensitive, but branch names are exact.
func BaseURL(raw string) string {
	base := strings.TrimRight(raw, "/")
	i := strings.LastIndexByte(base, '/')
	if i < 0 {
		return base
	}
	repo := strings.TrimSuffix(base[:i], "/refs/heads")
	switch base[i+1:] {
	case "main":
		if strings.EqualFold(repo, repository) || strings.EqualFold(repo, repository+"-revamped") {
			return Base
		}
	case "unstable-dev":
		if strings.EqualFold(repo, repository) {
			return UnstableBase
		}
	case "old":
		if strings.EqualFold(repo, repository) {
			return OldBase
		}
	}
	return base
}

func IsOfficialURL(raw string) bool {
	base := BaseURL(raw)
	return base == Base || base == UnstableBase || base == OldBase
}

// ReceiptSource is empty for the canonical installation root. The two names
// have both appeared on catalogue items, but neither denotes a user store.
func ReceiptSource(id string) string {
	if id == ID || id == LegacyID {
		return ""
	}
	return id
}

// Newer compares the dotted numeric versions used by desktop releases.
// Unrecognised versions do not justify replacing a packaged release.
func Newer(candidate, current string) bool {
	a := strings.Split(strings.TrimPrefix(candidate, "v"), ".")
	b := strings.Split(strings.TrimPrefix(current, "v"), ".")
	result := 0
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y uint64
		var err error
		if i < len(a) {
			x, err = strconv.ParseUint(a[i], 10, 32)
			if err != nil {
				return false
			}
		}
		if i < len(b) {
			y, err = strconv.ParseUint(b[i], 10, 32)
			if err != nil {
				return false
			}
		}
		if result == 0 {
			result = cmp.Compare(x, y)
		}
	}
	return result > 0
}
