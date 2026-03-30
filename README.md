# Flatten Comic (漫画压缩包平铺工具)

`flatten-comic` 是一个用 Go 编写的高效命令行工具，专门用于自动扫描并“平铺”漫画压缩包的文件结构，提升在漫画阅读器中的使用体验。

## 🌟 核心功能

- **自动检测嵌套**：智能识别压缩包内多余的顶层文件夹（例如 `Archive.zip -> Folder -> 01.jpg`）。
- **结构平铺**：将图片文件直接提取并打包到根目录（变为 `Archive.zip -> 01.jpg`）。
- **递归搜索**：能处理多层单一目录嵌套，直达图片所在的真实路径。
- **格式转换**：支持在处理过程中转换压缩包格式（如 `.rar` 转 `.cbz`）。
- **多线程并发**：充分利用多核 CPU，极速处理大量漫画资源。
- **安全验证**：使用 `7z t` 命令对新生成的压缩包进行完整性校验，确保文件不损坏。
- **Dry Run 模式**：支持仅检测不修改，方便预览哪些包需要处理。

## 📦 支持格式

- **输入格式**：`.zip`, `.rar`, `.7z`, `.cbz`, `.cbr`
- **输出格式**：`.zip`, `.rar`, `.7z`, `.cbz`, `.cbr`

## 🛠️ 环境要求

本工具依赖以下外部命令行工具，请确保它们已安装并添加到系统环境变量 `PATH` 中：

1.  **7-Zip (7z.exe)**：必须安装，用于绝大部分解压和压缩操作。
2.  **WinRAR (rar.exe)**：可选，仅在需要输出为 `.rar` 或 `.cbr` 格式时需要。工具会自动检测常用安装路径。

## 🚀 快速开始

### 安装

如果你已安装 Go 环境，可以直接编译：

```powershell
go build -ldflags="-s -w" -trimpath -o flatten-comic.exe main.go
```

或者直接运行项目中的 `build.bat`。

### 基本用法

在当前目录下扫描并处理：
```powershell
.\flatten-comic.exe
```

指定扫描目录：
```powershell
.\flatten-comic.exe -dir "C:\MyComics"
```

### 进阶示例

1.  **仅检测不修改 (预览模式)**：
    ```powershell
    .\flatten-comic.exe -dry-run
    ```

2.  **转换所有压缩包为 .cbz 格式**：
    ```powershell
    .\flatten-comic.exe -format cbz
    ```

3.  **使用 4 个并发线程处理**：
    ```powershell
    .\flatten-comic.exe -workers 4
    ```

4.  **详细输出模式 (显示解压/压缩过程)**：
    ```powershell
    .\flatten-comic.exe -v
    ```

## 📋 命令行参数

| 参数 | 说明 | 默认值 |
| :--- | :--- | :--- |
| `-dir` | 扫描的目标目录 | 当前目录 |
| `-workers` | 并发线程数 | CPU 核心数 (最大 8) |
| `-v` | 显示详细输出信息 | `false` |
| `-dry-run` | 仅检测嵌套，不执行实际重构 | `false` |
| `-rr` | 为 RAR/CBR 格式添加恢复记录百分比 | `10` |
| `-rar-path` | 手动指定 `rar.exe` 的路径 | 自动搜索 |
| `-format` | 目标输出格式 (如 zip, cbz, 7z...) | 保持原格式 |

## ⚖️ 开源协议

本项目采用 [MIT License](LICENSE) 开源。
