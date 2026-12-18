//go:build windows

package assets

import _ "embed"

// TwemojiFlagsTTF is a COLR/CPAL subset of Twemoji Mozilla containing only
// regional-indicator country flags and subdivision flags, embedded on Windows
// where Segoe UI Emoji omits flag glyphs.
//
//go:embed twemoji-flags.ttf
var TwemojiFlagsTTF []byte
