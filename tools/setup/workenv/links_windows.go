//go:build windows

package workenv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf16"
)

// IsDirLink 判断路径是否为符号链接或 Windows Junction（Reparse Point）。
func IsDirLink(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if data, ok := st.Sys().(*syscall.Win32FileAttributeData); ok {
		return data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// CreateDirLink 在 Windows 上创建指向 src 的目录 Junction（使用 cmd /u 固定 UTF-16LE 输出）。
func CreateDirLink(src, dst string) error {
	cmd := exec.Command("cmd", "/u", "/c", "mklink", "/J", dst, src)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(decodeUTF16LE(stderr.Bytes()))
		if detail == "" {
			detail = err.Error()
		}
		return fmt.Errorf("create junction %s -> %s: %s", dst, src, detail)
	}
	return nil
}

func samePathString(a, b string) bool {
	return strings.EqualFold(a, b)
}

func decodeUTF16LE(b []byte) string {
	if len(b) < 2 {
		return string(b)
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, binary.LittleEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u16))
}
