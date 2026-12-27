//go:build !windows

package workenv

import (
	"fmt"
	"os"
)

// IsDirLink 判断路径是否为符号链接。
func IsDirLink(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSymlink != 0
}

// CreateDirLink 在类 Unix 系统上创建指向 src 的符号链接。
func CreateDirLink(src, dst string) error {
	if err := os.Symlink(src, dst); err != nil {
		return fmt.Errorf("create symlink %s -> %s: %w", dst, src, err)
	}
	return nil
}

func samePathString(a, b string) bool {
	return a == b
}
