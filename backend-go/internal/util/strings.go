package util

import "strings"

// TrimSiteURL normalises a configured site URL the same way the Java
// PaymentController does: drop the trailing slash and a hard-coded :8080 port.
func TrimSiteURL(site string) string {
	site = strings.TrimSpace(strings.TrimRight(site, "/"))
	site = strings.Replace(site, ":8080", "", 1)
	return site
}
