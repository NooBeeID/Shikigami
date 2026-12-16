// Package browserproxy menyediakan reverse proxy loopback untuk tab browser internal.
package browserproxy

import "errors"

const (
	MaxHTMLBytes = 10 << 20
	PathPrefix   = "/p/"
	HTTPSMarker  = "https~" // penanda skema pada hostSegment
)

var (
	ErrInvalidURL     = errors.New("browserproxy: URL tidak valid")
	ErrHostNotAllowed = errors.New("browserproxy: host belum diizinkan")
)
