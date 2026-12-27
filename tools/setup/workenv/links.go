package workenv

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LinkOptions 控制 EnsureDirLink 的幂等与跳过策略。
type LinkOptions struct {
	// SkipIfSrcMissing 为 true 时，源目录不存在仅输出警告并跳过。
	SkipIfSrcMissing bool
	// SkipIfDstNotLink 为 true 时，目标路径已存在且不是目录链接时保留原路径并跳过。
	SkipIfDstNotLink bool
}

// RemoveDirOrLink 安全移除目录或目录链接：对符号链接/Windows Junction 仅删除链接自身，绝不穿透删除源目录。
func RemoveDirOrLink(path string) error {
	if !pathExists(path) && !IsDirLink(path) {
		return nil
	}
	if IsDirLink(path) {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove directory link %s: %w", path, err)
		}
		return nil
	}
	st, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("lstat %s: %w", path, err)
	}
	if st.IsDir() {
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove directory %s: %w", path, err)
		}
		return nil
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove file %s: %w", path, err)
	}
	return nil
}

// EnsureDirLink 确保 dst 是指向 src 的目录链接，已正确指向时幂等跳过。
func EnsureDirLink(src, dst string, opts LinkOptions) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("resolve src %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve dst %s: %w", dst, err)
	}
	if opts.SkipIfDstNotLink && pathExists(absDst) && !IsDirLink(absDst) {
		fmt.Printf("[warn] 目标已存在且不是目录链接，已保留跳过：%s\n", absDst)
		return nil
	}
	if !isDir(absSrc) {
		if opts.SkipIfSrcMissing {
			fmt.Printf("[warn] 源目录缺失，跳过创建链接：%s -> %s\n", absDst, absSrc)
			return nil
		}
		return fmt.Errorf("source directory does not exist: %s", absSrc)
	}
	if IsDirLink(absDst) {
		if resolvedDst, rErr := filepath.EvalSymlinks(absDst); rErr == nil {
			if resolvedSrc, sErr := filepath.EvalSymlinks(absSrc); sErr == nil && samePathString(resolvedDst, resolvedSrc) {
				return nil
			}
		}
	}
	if err := RemoveDirOrLink(absDst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(absDst), 0o755); err != nil {
		return fmt.Errorf("mkdir parent %s: %w", filepath.Dir(absDst), err)
	}
	return CreateDirLink(absSrc, absDst)
}

// EnsureFileLink 确保 dst 是指向 src 的硬链接；若跨盘或文件系统不支持则兜底复制。
func EnsureFileLink(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("resolve src %s: %w", src, err)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return fmt.Errorf("resolve dst %s: %w", dst, err)
	}
	if srcStat, sErr := os.Stat(absSrc); sErr == nil {
		if dstStat, dErr := os.Lstat(absDst); dErr == nil && os.SameFile(srcStat, dstStat) {
			return nil
		}
	} else {
		return fmt.Errorf("source file not found: %s: %w", absSrc, sErr)
	}
	if err := os.MkdirAll(filepath.Dir(absDst), 0o755); err != nil {
		return fmt.Errorf("mkdir parent %s: %w", filepath.Dir(absDst), err)
	}
	if pathExists(absDst) {
		if err := RemoveDirOrLink(absDst); err != nil {
			return err
		}
	}
	if err := os.Link(absSrc, absDst); err == nil {
		return nil
	}
	return CopyFile(absSrc, absDst)
}

// CopyFile 将单个文件复制到 dst，保留原始权限位。
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()

	st, err := in.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir parent %s: %w", filepath.Dir(dst), err)
	}
	if pathExists(dst) {
		if err := RemoveDirOrLink(dst); err != nil {
			return err
		}
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, st.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return fmt.Errorf("copy %s -> %s: %w", src, dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dst, err)
	}
	return nil
}

// CopyDir 递归复制目录（若 dst 已存在则先安全移除链接或旧目录）。
func CopyDir(src, dst string) error {
	if !isDir(src) {
		return fmt.Errorf("source directory does not exist: %s", src)
	}
	if err := RemoveDirOrLink(dst); err != nil {
		return err
	}
	return CopyDirMerge(src, dst)
}

// CopyDirMerge 递归将 src 内容复制到 dst，保留 dst 中已有的无关文件。
func CopyDirMerge(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(p)
			if err != nil {
				return err
			}
			_ = os.Remove(target)
			return os.Symlink(linkTarget, target)
		}
		return CopyFile(p, target)
	})
}
