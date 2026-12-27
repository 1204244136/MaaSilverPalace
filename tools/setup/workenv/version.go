package workenv

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type versionDocument struct {
	Versions map[string]string `json:"versions"`
}

// ReadVersions 读取 install/version.json 中的组件版本表（对齐 MaaEnd 结构）。
func ReadVersions(installDir string) map[string]string {
	path := filepath.Join(installDir, VersionFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}
	}
	var doc versionDocument
	if err := json.Unmarshal(raw, &doc); err == nil && doc.Versions != nil {
		return doc.Versions
	}
	// 兜底兼容扁平键值对 JSON，防止人工编辑后直接报错。
	flat := map[string]string{}
	if err := json.Unmarshal(raw, &flat); err == nil {
		return flat
	}
	return map[string]string{}
}

// WriteVersions 将组件版本表写入 install/version.json。
func WriteVersions(installDir string, versions map[string]string) error {
	path := filepath.Join(installDir, VersionFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(path), err)
	}
	payload, err := json.MarshalIndent(versionDocument{Versions: versions}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal version.json: %w", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
