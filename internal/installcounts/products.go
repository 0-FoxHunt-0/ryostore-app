package installcounts

import "strings"

// These names are public products, never command lines or package inventory.
var products = map[string]string{
	"ryoku": "desktop", "ryoku-on-nixos": "desktop",
	"oni-helper": "apps", "ryofiles": "apps", "ryoku-hub": "apps",
	"ryomanager": "apps", "ryoni": "apps", "ryoport": "apps",
	"ryostore-app": "apps", "ryotunes": "apps",
	"mika-agent": "tools", "prowl-engine": "tools", "ryoku-hyprdrive": "tools", "ryoku-query": "tools",
}

func Product(key string) bool {
	group, id, ok := strings.Cut(key, "/")
	return ok && group != "" && products[id] == group
}

func Failure(product, reason string) bool {
	if products[product] == "" {
		return false
	}
	switch reason {
	case "crash", "out-of-memory", "hang", "failed-start", "segfault", "abort", "illegal-instruction", "bus-error", "arithmetic-error":
		return true
	}
	return false
}

func validTotal(key string) bool {
	if validItem(key) {
		return true
	}
	if suffix, ok := strings.CutPrefix(key, "failures/"); ok {
		app, reason, found := strings.Cut(suffix, "/")
		return found && Failure(app, reason)
	}
	return false
}
