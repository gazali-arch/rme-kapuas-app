// Package rmekapuas menyematkan aset (template, statis, data wilayah) ke dalam biner.
package rmekapuas

import "embed"

// Assets berisi template, berkas statis, data wilayah, dan migrasi database.
//
//go:embed templates static data db/migrations
var Assets embed.FS
