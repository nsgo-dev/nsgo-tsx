//go:build nsgodev && !js

package devclient

// pageOrigin is the web page's origin, none elsewhere.
func pageOrigin() string { return "" }
