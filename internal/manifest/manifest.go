// Package manifest parses dependency declarations without invoking package managers.
package manifest

import "errors"

var errInvalidManifest = errors.New("invalid manifest structure")
