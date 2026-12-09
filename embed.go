// Package rmekapuas menyematkan aset (template, statis, data wilayah) ke dalam biner.
package rmekapuas

import "embed"

// Assets berisi template, berkas statis, dan data wilayah.
//
//go:embed templates static data
var Assets embed.FS
