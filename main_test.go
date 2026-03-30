package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestIsSupportedArchive(t *testing.T) {
	tests := []struct {
		ext  string
		want bool
	}{
		{".zip", true},
		{".cbz", true},
		{".rar", true},
		{".cbr", true},
		{".7z", true},
		{".ZIP", true},
		{".txt", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := isSupportedArchive(tt.ext); got != tt.want {
			t.Errorf("isSupportedArchive(%q) = %v; want %v", tt.ext, got, tt.want)
		}
	}
}

func TestFindInnermostSingleDir(t *testing.T) {
	tmpDir := t.TempDir()
	
	// 测试 1: 已经是平铺结构
	flatDir := filepath.Join(tmpDir, "flat")
	os.Mkdir(flatDir, 0755)
	os.WriteFile(filepath.Join(flatDir, "f1.txt"), []byte("data"), 0644)
	os.WriteFile(filepath.Join(flatDir, "f2.txt"), []byte("data"), 0644)
	
	if got := findInnermostSingleDir(flatDir); got != flatDir {
		t.Errorf("findInnermostSingleDir(flat) = %v; want %v", got, flatDir)
	}

	// 测试 2: 单层嵌套
	nested1 := filepath.Join(tmpDir, "nested1")
	inner1 := filepath.Join(nested1, "inner")
	os.MkdirAll(inner1, 0755)
	os.WriteFile(filepath.Join(inner1, "f1.txt"), []byte("data"), 0644)
	
	if got := findInnermostSingleDir(nested1); got != inner1 {
		t.Errorf("findInnermostSingleDir(nested1) = %v; want %v", got, inner1)
	}

	// 测试 3: 多层单目录嵌套
	nested2 := filepath.Join(tmpDir, "nested2")
	inner2 := filepath.Join(nested2, "a", "b", "c")
	os.MkdirAll(inner2, 0755)
	os.WriteFile(filepath.Join(inner2, "f1.txt"), []byte("data"), 0644)
	os.WriteFile(filepath.Join(inner2, "f2.txt"), []byte("data"), 0644)
	
	expected2 := inner2
	if got := findInnermostSingleDir(nested2); got != expected2 {
		t.Errorf("findInnermostSingleDir(nested2) = %v; want %v", got, expected2)
	}
}

// 辅助函数: 创建测试 zip 压缩包
func createTestZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := zip.NewWriter(f)
	defer w.Close()

	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		if err != nil {
			return err
		}
	}
	return nil
}

func TestDetectNesting(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. 平铺结构的 zip
	flatZip := filepath.Join(tmpDir, "flat.zip")
	createTestZip(flatZip, map[string]string{
		"a.jpg": "data",
		"b.jpg": "data",
	})
	
	isNested, root, err := detectNesting(flatZip)
	if err != nil {
		t.Fatalf("detectNesting(flat) failed: %v", err)
	}
	if isNested {
		t.Errorf("detectNesting(flat) should not be nested, got root: %s", root)
	}

	// 2. 嵌套结构的 zip
	nestedZip := filepath.Join(tmpDir, "nested.zip")
	createTestZip(nestedZip, map[string]string{
		"Folder/a.jpg": "data",
		"Folder/b.jpg": "data",
	})
	
	isNested, root, err = detectNesting(nestedZip)
	if err != nil {
		t.Fatalf("detectNesting(nested) failed: %v", err)
	}
	if !isNested || root != "Folder" {
		t.Errorf("detectNesting(nested) want nested in 'Folder', got isNested=%v, root=%s", isNested, root)
	}
}

func TestProcessArchive(t *testing.T) {
	tmpDir := t.TempDir()

	// 构造一个嵌套的 zip
	archivePath := filepath.Join(tmpDir, "to_flatten.zip")
	createTestZip(archivePath, map[string]string{
		"MyManga/01.jpg": "image1",
		"MyManga/02.jpg": "image2",
	})

	// 执行平铺 (targetFormat="", dryRun=false, verbose=true)
	status, err := processArchive(archivePath, "", false, true, 10, "")
	if err != nil {
		t.Fatalf("processArchive failed: %v", err)
	}
	if status != "success" {
		t.Errorf("processArchive status want success, got %s", status)
	}

	// 验证结果: 应该变为平铺结构
	isNested, root, err := detectNesting(archivePath)
	if err != nil {
		t.Fatalf("detectNesting after flatten failed: %v", err)
	}
	if isNested {
		t.Errorf("processed archive should be flat, but got root: %s", root)
	}
}

func TestProcessArchiveFormatConversion(t *testing.T) {
	tmpDir := t.TempDir()

	// 构造一个嵌套的 zip
	archivePath := filepath.Join(tmpDir, "convert.zip")
	createTestZip(archivePath, map[string]string{
		"Chapter1/img.jpg": "data",
	})

	// 执行平铺并转换为 cbz
	status, err := processArchive(archivePath, "cbz", false, true, 10, "")
	if err != nil {
		t.Fatalf("processArchive conversion failed: %v", err)
	}
	if status != "success" {
		t.Errorf("processArchive status want success, got %s", status)
	}

	// 验证原 zip 已删除，新 cbz 已生成
	if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
		t.Error("original .zip should be deleted")
	}
	
	newPath := filepath.Join(tmpDir, "convert.cbz")
	if _, err := os.Stat(newPath); os.IsNotExist(err) {
		t.Error("new .cbz should exist")
	}

	// 验证新包结构为平铺
	isNested, _, err := detectNesting(newPath)
	if err != nil {
		t.Fatalf("detectNesting on new cbz failed: %v", err)
	}
	if isNested {
		t.Error("new cbz should be flat")
	}
}
