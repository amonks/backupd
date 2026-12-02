package daemon

import (
	"net/http"
	"strings"
)

// basePath is the path the dashboard is mounted at, as the browser sees
// it, taken from the X-Forwarded-Prefix a reverse proxy sets. It ends
// without a trailing slash, so every link is basePath + "/something"
// and a root mount yields exactly "/something".
//
// The daemon reads the header rather than its own URL because a proxy
// strips the prefix before forwarding: the request arrives at "/global"
// whether the browser asked for "/global" or "/backupd/global", and
// only the header says which.
func basePath(req *http.Request) string {
	return validPrefix(req.Header.Get("X-Forwarded-Prefix"))
}

// validPrefix normalizes a mount point to the empty string or a safe
// single-slash root-relative "/prefix" with no trailing slash. Anything
// that is not root-relative (e.g. a javascript: scheme, protocol-relative
// "//host", backslashes, whitespace, or control bytes) is rejected as "".
func validPrefix(p string) string {
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return ""
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c <= 0x20 || c >= 0x7f {
			return ""
		}
		switch c {
		case '\\', '?', '#', '"', '\'', '`', '<', '>', '(', ')', ';':
			return ""
		}
	}
	return strings.TrimRight(p, "/")
}
