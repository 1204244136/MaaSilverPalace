package workenv

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// MirrorURLs 为 GitHub 上游直链生成加速镜像候选列表。
func MirrorURLs(upstream string) []string {
	return []string{
		"https://gh-proxy.org/" + upstream,
		"https://ghfast.top/" + upstream,
		"https://gh-proxy.com/" + upstream,
		upstream,
	}
}

// ResolveURLs 根据 noMirror 开关返回下载候选地址列表。
func ResolveURLs(upstream string, noMirror bool) []string {
	if noMirror {
		return []string{upstream}
	}
	return MirrorURLs(upstream)
}

// OCRURLs 返回 ppocr_v6/small 模型文件的下载地址列表。
func OCRURLs(filename string, noMirror bool) []string {
	raw := "https://raw.githubusercontent.com/MaaXYZ/MaaCommonAssets/" + OCRCommit + "/OCR/ppocr_v6/small/" + filename
	if noMirror {
		return []string{raw}
	}
	urls := MirrorURLs(raw)
	if filename == "det.onnx" {
		cdn := "https://cdn.jsdelivr.net/gh/MaaXYZ/MaaCommonAssets@" + OCRCommit + "/OCR/ppocr_v6/small/" + filename
		urls = append([]string{cdn}, urls...)
	}
	return urls
}

// CleanCache 清空下载缓存目录。
func CleanCache(cacheDir string) error {
	if !pathExists(cacheDir) {
		fmt.Printf("[cache] 缓存目录为空：%s\n", cacheDir)
		return nil
	}
	if err := os.RemoveAll(cacheDir); err != nil {
		return fmt.Errorf("clean cache %s: %w", cacheDir, err)
	}
	fmt.Printf("[cache] 已清空 %s\n", cacheDir)
	return nil
}

// IsValidArchive 检查归档文件是否存在且结构完整。
func IsValidArchive(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() == 0 {
		return false
	}
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return isValidTarGz(path)
	}
	return isValidZip(path)
}

func isValidZip(path string) bool {
	r, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	_ = r.Close()
	return true
}

func isValidTarGz(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		_, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// DownloadChecked 下载文件到 dest（已有完整缓存时直接复用），写入 .part 临时文件校验完成后原子替换。
func DownloadChecked(urls []string, dest string, verifyArchive bool) error {
	if st, err := os.Stat(dest); err == nil && !st.IsDir() && st.Size() > 0 {
		if !verifyArchive || IsValidArchive(dest) {
			return nil
		}
		fmt.Printf("[cache] 检测到损坏或不完整的缓存文件，已删除：%s\n", filepath.Base(dest))
		_ = os.Remove(dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("mkdir cache %s: %w", filepath.Dir(dest), err)
	}
	part := dest + ".part"
	curlBin := findCurl()
	var errs []string
	for _, rawURL := range urls {
		host := urlHost(rawURL)
		var err error
		if curlBin != "" {
			fmt.Printf("  [%s] 正在下载 %s (curl) ...\n", host, filepath.Base(dest))
			err = downloadViaCurl(curlBin, rawURL, part)
		} else {
			err = downloadViaHTTP(rawURL, host, filepath.Base(dest), part)
		}
		if err == nil {
			if st, sErr := os.Stat(part); sErr != nil || st.Size() <= 0 {
				err = errors.New("downloaded file is empty")
			} else if verifyArchive && !IsValidArchive(part) {
				err = errors.New("archive integrity check failed")
			} else if rErr := os.Rename(part, dest); rErr != nil {
				err = fmt.Errorf("rename %s -> %s: %w", part, dest, rErr)
			} else {
				fmt.Printf("  [%s] %s: 完成 (%.1f MB)\n", host, filepath.Base(dest), float64(st.Size())/1048576.0)
				return nil
			}
		}
		_ = os.Remove(part)
		errs = append(errs, fmt.Sprintf("%s: %v", host, err))
		fmt.Printf("  [retry] %s 失败：%v\n", host, err)
	}
	return fmt.Errorf("download %s failed: %s", filepath.Base(dest), strings.Join(errs, "; "))
}

func findCurl() string {
	for _, name := range []string{"curl.exe", "curl"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func downloadViaCurl(curlBin, rawURL, part string) error {
	cmd := exec.Command(
		curlBin,
		"-fsSL",
		"--connect-timeout", "15",
		"--speed-time", "20",
		"--speed-limit", "1024",
		"--retry", "2",
		"--retry-delay", "1",
		"-A", UserAgent,
		"-o", part,
		rawURL,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func downloadViaHTTP(rawURL, host, name, part string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http status %s", resp.Status)
	}
	out, err := os.Create(part)
	if err != nil {
		return err
	}
	const step = 10 * 1024 * 1024
	var written, next int64 = 0, step
	buf := make([]byte, 256*1024)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				_ = out.Close()
				return wErr
			}
			written += int64(n)
			if written >= next {
				if resp.ContentLength > 0 {
					fmt.Printf("  [%s] %s: %.1f / %.1f MB\n", host, name, float64(written)/1048576.0, float64(resp.ContentLength)/1048576.0)
				} else {
					fmt.Printf("  [%s] %s: %.1f MB\n", host, name, float64(written)/1048576.0)
				}
				next += step
			}
		}
		if errors.Is(rErr, io.EOF) {
			break
		}
		if rErr != nil {
			_ = out.Close()
			return rErr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if resp.ContentLength > 0 && written != resp.ContentLength {
		return fmt.Errorf("truncated response (%d/%d bytes)", written, resp.ContentLength)
	}
	return nil
}

func urlHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Host
}

// ExtractFullZip 将 MaaFramework SDK zip 完整解压到临时目录，定位含 bin/ 的 SDK 根目录并复制到 dstDir（保留 include/lib/share/symbol/tools）。
func ExtractFullZip(zipPath, dstDir string) error {
	tmpDir, err := os.MkdirTemp("", "maasp-sdk-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if err := extractZip(zipPath, tmpDir, nil, false); err != nil {
		return fmt.Errorf("extract %s: %w", zipPath, err)
	}
	sdkRoot := findSDKRoot(tmpDir)
	if sdkRoot == "" {
		return fmt.Errorf("cannot locate bin/ directory inside %s", zipPath)
	}
	if err := CopyDir(sdkRoot, dstDir); err != nil {
		return fmt.Errorf("install full sdk to %s: %w", dstDir, err)
	}
	return nil
}

func findSDKRoot(root string) string {
	var found string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() || found != "" {
			return nil
		}
		if d.Name() == "bin" {
			found = filepath.Dir(p)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// ExtractArchiveFiltered 解压 .zip 或 .tar.gz 归档至 dstDir，并跳过指定顶层文件名。
func ExtractArchiveFiltered(archivePath, dstDir string, excludeNames map[string]bool) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dstDir, err)
	}
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		return extractTarGz(archivePath, dstDir, excludeNames)
	}
	return extractZip(archivePath, dstDir, excludeNames, true)
}

func safeJoin(dstDir, name string) (string, error) {
	cleaned := strings.ReplaceAll(name, "\\", "/")
	for strings.HasPrefix(cleaned, "./") {
		cleaned = cleaned[2:]
	}
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" {
		return "", nil
	}
	target := filepath.Join(dstDir, filepath.FromSlash(cleaned))
	absDst, err := filepath.Abs(dstDir)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absDst, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe archive member: %s", name)
	}
	return absTarget, nil
}

func extractZip(zipPath, dstDir string, excludeNames map[string]bool, filterBaseName bool) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if filterBaseName && excludeNames[filepath.Base(name)] {
			continue
		}
		outPath, err := safeJoin(dstDir, name)
		if err != nil {
			return err
		}
		if outPath == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if runtime.GOOS != "windows" {
			ext := strings.ToLower(filepath.Ext(outPath))
			if ext == "" || ext == ".so" || ext == ".dylib" {
				mode |= 0o111
			}
		}
		if err := writeZipFile(f, outPath, mode); err != nil {
			return err
		}
	}
	return nil
}

func writeZipFile(f *zip.File, outPath string, mode os.FileMode) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func extractTarGz(tarPath, dstDir string, excludeNames map[string]bool) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := strings.ReplaceAll(hdr.Name, "\\", "/")
		if excludeNames[filepath.Base(name)] {
			continue
		}
		outPath, err := safeJoin(dstDir, name)
		if err != nil {
			return err
		}
		if outPath == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(hdr.Mode).Perm()
		if mode == 0 {
			mode = 0o644
		}
		if runtime.GOOS != "windows" {
			ext := strings.ToLower(filepath.Ext(outPath))
			if ext == "" || ext == ".so" || ext == ".dylib" {
				mode |= 0o111
			}
		}
		if err := writeStreamFile(tr, outPath, mode); err != nil {
			return err
		}
	}
}

func writeStreamFile(r io.Reader, outPath string, mode os.FileMode) error {
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
