# YuruiBili

基于 [Yurui](https://github.com/ScaredCube/Yurui)（[MyGo](https://github.com/egoist/mygo)）构建的纯 Go 原生跨平台 B 站视频下载工具，无需浏览器内核或额外运行库。

## 特性

- **多类型解析**：支持投稿视频（BV/av、单 P/多 P）、番剧/影视（ep/ss/md）、课程（cheese）、收藏夹、UP 主空间、合集/视频列表、稍后再看、历史记录、每周必看、音频/歌单（au/am）及 `b23.tv` 短链。
- **侧边栏与流畅切换**：左侧集成「稍后再看」与个人收藏夹列表，支持右键菜单、原地分页刷新（仅更新封面与列表）、页码快速跳转及翻页过渡动画。
- **下载与附加资源**：支持多线程 DASH 音视频下载、画质/编码/音质/封装格式（MP4/MKV）选择，以及封面、XML 弹幕与 CC/AI 字幕下载（SRT/ASS/LRC/TXT/JSON）。
- **登录与外观**：支持 B 站 App 扫码登录与 Cookie 登录，内置多套配色、深浅色与对比度切换。
- **绿色便携**：配置文件 `config.json` 与默认下载目录 `downloads/` 均保存在程序运行目录，不写入系统配置路径。
- **FFmpeg 辅助**：Windows 端支持在「偏好设置」中一键下载并仅保留 `ffmpeg.exe`；Linux 与 macOS 提供常用包管理器安装命令一键复制。

## 下载与运行

前往 [Releases](../../releases) 下载对应平台压缩包解压运行：

- Windows x64：`YuruiBili-<tag>-windows-amd64.zip`
- macOS Apple Silicon：`YuruiBili-<tag>-darwin-arm64.tar.gz`
- Linux x64：`YuruiBili-<tag>-linux-amd64.tar.gz`

> macOS 首次运行如遇未签名提示，可在终端执行 `xattr -d com.apple.quarantine ./YuruiBili`。

## 从源码构建

需要 Go 1.27.3 及以上版本，纯 Go 即可交叉编译（`CGO_ENABLED=0`）：

```bash
# 本地运行
go run .

# Windows x64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o YuruiBili.exe .

# macOS arm64
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o YuruiBili .

# Linux x64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o YuruiBili .
```

## 致谢

- [ScottSloan/Bili23-Downloader](https://github.com/ScottSloan/Bili23-Downloader)：B 站解析、登录与下载接口参考。
- [ScaredCube/Yurui](https://github.com/ScaredCube/Yurui)：基于 [MyGo](https://github.com/egoist/mygo) 的原生桌面 UI 组件库。
- [Lucide](https://lucide.dev)：应用内嵌矢量图标（ISC License，见 `app/icons/LICENSE`）。

## License

本项目基于 [MIT License](LICENSE) 开源，仅供学习与个人合理使用。
