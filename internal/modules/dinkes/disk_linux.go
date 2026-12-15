//go:build linux

package dinkes

import (
	"fmt"
	"syscall"
)

// diskInfo membaca kapasitas volume tempat path berada (Linux, server produksi).
func diskInfo(path string) (DiskInfo, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return DiskInfo{}, fmt.Errorf("statfs %q: %w", path, err)
	}
	bs := uint64(st.Bsize) // #nosec G115 -- ukuran blok bernilai positif
	return DiskInfo{Total: st.Blocks * bs, Bebas: st.Bavail * bs}, nil
}
