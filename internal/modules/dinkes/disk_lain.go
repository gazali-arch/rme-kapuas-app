//go:build !linux

package dinkes

// diskInfo tidak tersedia di luar Linux (server produksi memakai Linux; lingkungan pengembangan Windows tidak).
func diskInfo(string) (DiskInfo, error) { return DiskInfo{}, ErrDiskTiada }
