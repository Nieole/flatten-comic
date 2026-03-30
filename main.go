package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// 进度信息结构
type Progress struct {
	totalArchives  int
	processedCount int
	skippedCount   int
	failedCount    int
	mu             sync.Mutex
	startTime      time.Time
}

func (p *Progress) record(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.processedCount++
	switch status {
	case "skipped":
		p.skippedCount++
	case "failed":
		p.failedCount++
	}
}

func (p *Progress) print() {
	p.mu.Lock()
	defer p.mu.Unlock()
	elapsed := time.Since(p.startTime)
	successCount := p.processedCount - p.skippedCount - p.failedCount
	fmt.Printf("\r处理进度: %d/%d 完成 (成功: %d, 跳过: %d, 失败: %d) - 耗时: %v",
		p.processedCount, p.totalArchives, successCount, p.skippedCount, p.failedCount, elapsed.Round(time.Second))
}

// 检查是否是支持的压缩包
func isSupportedArchive(ext string) bool {
	ext = strings.ToLower(ext)
	return ext == ".zip" || ext == ".rar" || ext == ".7z" || ext == ".cbz" || ext == ".cbr"
}

// 尝试解析 rar 可执行文件的路径
func resolveRarPath(userPath string) string {
	if userPath != "" {
		return userPath
	}
	if path, err := exec.LookPath("rar"); err == nil {
		return path
	}
	commonPaths := []string{
		`C:\Program Files\WinRAR\rar.exe`,
		`C:\Program Files (x86)\WinRAR\rar.exe`,
	}
	for _, p := range commonPaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "rar"
}

// 解析 7z l 的输出，返回文件树并判断是否有嵌套
func detectNesting(archivePath string) (bool, string, error) {
	// 添加 -sccUTF-8 参数，强制 7z 使用 UTF-8 输出控制台文本，防止 Windows 下的中文乱码
	cmd := exec.Command("7z", "l", "-slt", "-sccUTF-8", archivePath)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return false, "", fmt.Errorf("读取压缩包失败: %w", err)
	}

	lines := strings.Split(out.String(), "\n")
	var paths []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Path = ") {
			path := strings.TrimPrefix(line, "Path = ")
			// 忽略压缩包自身的路径（通常是第一条）或者空路径
			if path != "" && path != filepath.Base(archivePath) && !filepath.IsAbs(path) {
				paths = append(paths, filepath.ToSlash(path))
			}
		}
	}

	if len(paths) == 0 {
		return false, "", nil // 空压缩包
	}

	// 找到所有文件的共同顶级目录
	var commonRoot string
	isNested := true

	for i, path := range paths {
		parts := strings.Split(path, "/")
		if len(parts) == 0 || parts[0] == "" {
			continue // 跳过异常路径
		}
		topLevel := parts[0]

		if i == 0 {
			commonRoot = topLevel
		} else if topLevel != commonRoot {
			isNested = false
			break
		}
	}

	if isNested && commonRoot != "" {
		// 进一步检查 commonRoot 是否确实是一个目录（而不是唯一的一个文件）
		// 如果只有1个文件，也认为不需要平铺
		if len(paths) == 1 && !strings.Contains(paths[0], "/") {
			return false, "", nil
		}
		return true, commonRoot, nil
	}

	return false, "", nil
}

// 执行平铺处理
func processArchive(archivePath string, targetFormat string, dryRun bool, verbose bool, rrPercent int, userRarPath string) (string, error) {
	isNested, nestedRoot, err := detectNesting(archivePath)
	if err != nil {
		return "failed", err
	}

	if !isNested {
		if verbose {
			fmt.Printf("\n[跳过] %s (已经是平铺结构)\n", filepath.Base(archivePath))
		}
		return "skipped", nil
	}

	if verbose || dryRun {
		fmt.Printf("\n[发现嵌套] %s -> 根目录: %s\n", filepath.Base(archivePath), nestedRoot)
	}

	if dryRun {
		return "success", nil // Dry run 不执行实际操作
	}

	// 1. 创建临时目录
	tempDir, err := os.MkdirTemp(filepath.Dir(archivePath), "flatten_temp_*")
	if err != nil {
		return "failed", fmt.Errorf("创建临时目录失败: %w", err)
	}
	defer os.RemoveAll(tempDir) // 确保无论如何最后删除临时目录

	// 2. 解压到临时目录
	extractCmd := exec.Command("7z", "x", archivePath, "-o"+tempDir)
	if verbose {
		extractCmd.Stdout = os.Stdout
		extractCmd.Stderr = os.Stderr
	}
	if err := extractCmd.Run(); err != nil {
		return "failed", fmt.Errorf("解压失败: %w", err)
	}

	// 3. 构建新的压缩包名称
	originalExt := strings.ToLower(filepath.Ext(archivePath))
	ext := originalExt
	if targetFormat != "" {
		if !strings.HasPrefix(targetFormat, ".") {
			ext = "." + targetFormat
		} else {
			ext = targetFormat
		}
	}
	
	newArchivePath := archivePath + ".new"
	
	// 嵌套目标路径: tempDir / nestedRoot
	targetSourceDir := findInnermostSingleDir(tempDir)

	// 4. 重新压缩
	if err := createArchive(targetSourceDir, newArchivePath, ext, rrPercent, userRarPath, verbose); err != nil {
		os.Remove(newArchivePath) // 清理失败生成的文件
		return "failed", fmt.Errorf("重新压缩失败: %w", err)
	}

	// 5. 验证新包
	if err := verifyArchive(newArchivePath, verbose); err != nil {
		os.Remove(newArchivePath)
		return "failed", fmt.Errorf("验证新包失败: %w", err)
	}

	// 6. 替换原文件
	if err := os.Remove(archivePath); err != nil {
		return "failed", fmt.Errorf("删除原包失败: %w (新包位于 %s)", err, newArchivePath)
	}
	
	// 确认最终的文件名，如果有格式转换需要修改扩展名
	finalArchivePath := archivePath
	if ext != originalExt {
		finalArchivePath = strings.TrimSuffix(archivePath, filepath.Ext(archivePath)) + ext
	}
	
	if err := os.Rename(newArchivePath, finalArchivePath); err != nil {
		return "failed", fmt.Errorf("重命名新包失败: %w", err)
	}

	if verbose {
		fmt.Printf("\n[成功] %s 已重新打包为平铺结构", filepath.Base(archivePath))
		if ext != originalExt {
			fmt.Printf(" (并转换为 %s 格式)", ext)
		}
		fmt.Println()
	}
	return "success", nil
}

// 递归查找最内层的单一目录
func findInnermostSingleDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir
	}

	// 如果当前目录只有1个子元素，且该元素是目录，则继续深入
	if len(entries) == 1 && entries[0].IsDir() {
		return findInnermostSingleDir(filepath.Join(dir, entries[0].Name()))
	}
	
	// 否则当前目录就是应该被平铺的根目录
	return dir
}

// 统一压缩函数，支持目录平铺
func createArchive(sourceDir, archiveName, ext string, rrPercent int, userRarPath string, verbose bool) error {
	var cmd *exec.Cmd

	absArchiveName, err := filepath.Abs(archiveName)
	if err != nil {
		return err
	}

	switch ext {
	case ".zip", ".cbz":
		cmd = exec.Command("7z", "a", "-tzip", "-mx=9", absArchiveName, ".")
	case ".7z":
		cmd = exec.Command("7z", "a", "-t7z", "-mx=9", absArchiveName, ".")
	case ".rar", ".cbr":
		resolvedRarPath := resolveRarPath(userRarPath)
		args := []string{"a", "-m5", "-ep1", absArchiveName, "."}
		if rrPercent > 0 {
			args = append(args, fmt.Sprintf("-rr%dp", rrPercent))
		}
		cmd = exec.Command(resolvedRarPath, args...)
	default:
		return fmt.Errorf("不支持的格式: %s", ext)
	}

	cmd.Dir = sourceDir

	var stderr bytes.Buffer
	if verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stderr = &stderr
	}

	err = cmd.Run()
	if err != nil {
		errorMsg := stderr.String()
		if ext == ".rar" || ext == ".cbr" {
			return fmt.Errorf("rar 命令执行失败 (%v). 错误信息: %s", err, errorMsg)
		}
		return fmt.Errorf("压缩命令执行失败 (%v). 错误信息: %s", err, errorMsg)
	}
	return nil
}

// 统一验证函数
func verifyArchive(archiveName string, verbose bool) error {
	cmd := exec.Command("7z", "t", archiveName)
	if verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	return cmd.Run()
}

func main() {
	var (
		rootDir     string
		workerCount int
		verbose     bool
		dryRun      bool
		rrPercent   int
		rarPath     string
		targetFormat string
	)

	pwd, err := os.Getwd()
	if err != nil {
		log.Fatal("获取当前工作目录失败:", err)
	}

	defaultWorkers := runtime.NumCPU()
	if defaultWorkers > 8 {
		defaultWorkers = 8
	}

	flag.StringVar(&rootDir, "dir", pwd, "扫描目录 (默认当前目录)")
	flag.IntVar(&workerCount, "workers", defaultWorkers, "并发处理的工作线程数")
	flag.BoolVar(&verbose, "v", false, "显示详细输出")
	flag.BoolVar(&dryRun, "dry-run", false, "仅检测，不执行重建")
	flag.IntVar(&rrPercent, "rr", 10, "RAR 恢复记录百分比 (仅对 rar/cbr 格式有效, 默认 10)")
	flag.StringVar(&rarPath, "rar-path", "", "手动指定 rar.exe 的路径")
	flag.StringVar(&targetFormat, "format", "", "指定处理后的压缩包格式 (如 zip, cbz, 7z, rar, cbr)。留空则保持原格式")
	flag.Parse()
	
	if targetFormat != "" {
		targetFormat = strings.ToLower(targetFormat)
		if !strings.HasPrefix(targetFormat, ".") {
			targetFormat = "." + targetFormat
		}
		if !isSupportedArchive(targetFormat) {
			log.Fatalf("不支持的目标格式: %s", targetFormat)
		}
	}

	if !filepath.IsAbs(rootDir) {
		rootDir = filepath.Join(pwd, rootDir)
	}
	rootDir = filepath.Clean(rootDir)

	if _, err := os.Stat(rootDir); os.IsNotExist(err) {
		log.Fatalf("目录 %s 不存在", rootDir)
	}

	fmt.Printf("扫描目录: %s\n", rootDir)
	if dryRun {
		fmt.Println("[Dry Run 模式] 仅检测，不会修改文件")
	}

	// 收集压缩包
	var archives []string
	err = filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && isSupportedArchive(filepath.Ext(path)) {
			archives = append(archives, path)
		}
		return nil
	})

	if err != nil {
		log.Fatalf("扫描目录时出错: %v", err)
	}

	if len(archives) == 0 {
		fmt.Println("未找到支持的压缩包文件")
		return
	}

	fmt.Printf("找到 %d 个压缩包，开始检测...\n", len(archives))

	progress := &Progress{
		totalArchives: len(archives),
		startTime:     time.Now(),
	}

	jobs := make(chan string, len(archives))
	var wg sync.WaitGroup

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for archPath := range jobs {
				status, err := processArchive(archPath, targetFormat, dryRun, verbose, rrPercent, rarPath)
				if err != nil {
					log.Printf("\n[错误] 处理 %s 失败: %v\n", filepath.Base(archPath), err)
				}
				progress.record(status)
				if !verbose {
					progress.print()
				}
			}
		}()
	}

	for _, archPath := range archives {
		jobs <- archPath
	}
	close(jobs)
	wg.Wait()

	if !verbose {
		fmt.Println() // 换行
	}
	fmt.Println("处理完成!")
}
