# chrelyonly-ffmpeg-api-go

基于 Go 语言与 FFmpeg 开发的高性能多媒体处理 HTTP API 服务。提供视频提取 MP3、透明抠图生成 GIF、指定颜色替换、素材合成（图片叠加与旋转）等丰富功能。

---

## ✨ 核心功能

1. **🎵 MP4 提取 MP3 音频（新增）**
   - 接口：`POST /ffmpeg/extractMp3` （别名 `POST /ffmpeg/mp4ToMp3`）
   - 传入视频网络 URL 地址，服务自动下载视频并调用 FFmpeg 提取高品质 MP3 音频。
   - **核心命令**：`ffmpeg -i input.mp4 -vn -codec:a libmp3lame -q:a 2 output.mp3`
   - 支持直接**文件流流式下载**或**Base64 JSON**两种返回格式。

2. **🖼️ 透明抠图生成 GIF**
   - 接口：`POST /ffmpeg/generate`
   - 传入图片 Base64 数据与抠图颜色（ColorKey），自动过滤指定颜色背景并导出带有透明通道的 GIF。

3. **🎨 图片指定颜色替换**
   - 接口：`POST /ffmpeg/replaceColor`
   - 基于色彩容差算法，动态将图片中的源颜色替换为目标颜色，并导出 PNG。

4. **🧩 素材图片叠加合成**
   - 接口：`POST /ffmpeg/synthesis`
   - 将本地素材图片按照指定的缩放、角度旋转和坐标偏移叠加（Overlay）到目标图片上。

5. **💓 健康检查**
   - 接口：`GET /health` 或 `GET /ping`
   - 检查 API 服务运行状态与 FFmpeg 可执行文件路径。

---

## 🛠️ 优化与架构改进

- **模块化拆分**：将原有的单文件架构重构拆分为 `config`（配置）、`handlers`（业务路由）、`ffmpeg`（FFmpeg 进程执行）、`downloader`（流式下载与大小限制）、`utils`（工具与垃圾回收）和单元/集成测试。
- **自动垃圾回收与资源保护**：每次请求处理完成后立即清理临时目录（`defer os.RemoveAll`），同时保留定时后台清理任务，防止高并发下磁盘爆满。
- **上下文感知与超时控制**：FFmpeg 命令与网络下载绑定 HTTP Request Context，客户端中断连接时立即终止底层 FFmpeg 进程，避免 CPU 与内存资源浪费。
- **环境变量配置**：支持通过环境变量灵活配置服务端口、超时时间、存储路径及最大下载限制。

---

## 🚀 快速开始

### 1. 环境准备

- **Go**: 1.22+
- **FFmpeg**: 需在系统中安装 FFmpeg（且包含 `libmp3lame` 编码器），并添加到系统环境变量 `PATH` 中。

验证 FFmpeg 安装：
```bash
ffmpeg -version
```

### 2. 本地运行与测试

```bash
# 下载依赖与单元测试
go test -v ./...

# 运行服务
go run .
```

启动成功后输出：
```text
📂 临时文件根目录: .../temp
📂 合成图片根目录: .../images
🎬 FFmpeg 可执行文件: .../ffmpeg
🚀 Server running at http://localhost:2233
```

### 3. Docker Compose 部署

项目根目录下提供了 `docker-compose.yml` 配置文件：

```bash
docker-compose up -d --build
```

---

## ⚙️ 环境变量配置

支持通过环境变量调整服务行为：

| 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `PORT` | `2233` | HTTP 服务监听端口 |
| `MAX_JSON_BODY_SIZE` | `10485760` (10MB) | 请求体 JSON 最大字节数 |
| `MAX_DOWNLOAD_SIZE` | `524288000` (500MB) | 提取 MP3 视频文件最大下载大小 |
| `FFMPEG_IMAGE_TIMEOUT` | `30s` | 图片处理 FFmpeg 超时时间 |
| `FFMPEG_VIDEO_TIMEOUT` | `5m` | 视频转 MP3 FFmpeg 超时时间 |
| `DOWNLOAD_TIMEOUT` | `3m` | 网络视频下载超时时间 |
| `TEMP_DIR` | `./temp` | 临时处理文件存储目录 |
| `IMAGE_DIR` | `./images` | 合成素材根目录 |
| `FFMPEG_PATH` | 自动查找 | 自定义 FFmpeg 可执行文件路径 |

---

## 📖 API 接口文档

### 1. MP4 提取 MP3 音频 (`/ffmpeg/extractMp3`)

**请求方式**：`POST`
**Content-Type**：`application/json`

#### 请求参数

| 字段名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `url` | `string` | **是** | 需提取音频的 MP4 / 视频资源 URL |
| `format` | `string` | 否 | 返回格式：`"binary"`（默认，直接流式文件下载）或 `"base64"`（JSON 数据返回） |
| `as_base64` | `bool` | 否 | 是否以 Base64 格式返回 JSON 响应（与 `format: "base64"` 作用相同） |

#### 请求示例 1：流式下载 MP3 文件

```bash
curl -X POST http://localhost:2233/ffmpeg/extractMp3 \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/video.mp4"}' \
  --output result.mp3
```

#### 请求示例 2：获取 Base64 JSON 格式

```bash
curl -X POST http://localhost:2233/ffmpeg/extractMp3 \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://example.com/video.mp4",
    "format": "base64"
  }'
```

**响应示例 (JSON)**：
```json
{
  "code": 200,
  "msg": "提取 MP3 成功",
  "data": {
    "ext": "mp3",
    "filename": "output.mp3",
    "size": 1234567,
    "base64": "data:audio/mp3;base64,SUQzBAAAAAAAI1RTU0UAAAAPAAADTGF2ZjYy..."
  }
}
```

---

### 2. 透明抠图生成 GIF (`/ffmpeg/generate`)

**请求方式**：`POST`
**Content-Type**：`application/json`

#### 请求参数

| 字段名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `image` | `string` | **是** | 原始图片的 Base64 编码（支持包含 `data:image/png;base64,` 前缀） |
| `color` | `string` | 否 | 扣除背景颜色，16 进制 RGB，默认 `"0xFEFEFE"` (例如 `"0xFEFEFE"` 或 `"#FEFEFE"`) |
| `similarity`| `number` | 否 | 相似度匹配容差 (0 ~ 1)，默认 `0.02` |
| `blend` | `number` | 否 | 边缘混合融合度 (0 ~ 1)，默认 `0.0` |

#### 请求示例

```bash
curl -X POST http://localhost:2233/ffmpeg/generate \
  -H "Content-Type: application/json" \
  -d '{
    "image": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAA...",
    "color": "0xFEFEFE",
    "similarity": 0.02,
    "blend": 0.0
  }'
```

**响应示例**：
```json
{
  "code": 200,
  "msg": "合成成功",
  "data": {
    "ext": "gif",
    "color": "0xFEFEFE",
    "similarity": 0.02,
    "blend": 0,
    "base64": "data:image/gif;base64,R0lGODlh..."
  }
}
```

---

### 3. 图片指定颜色替换 (`/ffmpeg/replaceColor`)

**请求方式**：`POST`
**Content-Type**：`application/json`

#### 请求参数

| 字段名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `image` | `string` | **是** | 原始图片的 Base64 编码 |
| `color` | `string` | **是** | 替换前的目标颜色（如 `"0xFEFEFE"` 或 `"#FEFEFE"`） |
| `targetColor` | `string` | **是** | 替换后的新颜色（如 `"0xFF0000"`） |

#### 请求示例

```bash
curl -X POST http://localhost:2233/ffmpeg/replaceColor \
  -H "Content-Type: application/json" \
  -d '{
    "image": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAA...",
    "color": "0xFEFEFE",
    "targetColor": "0xFF0000"
  }'
```

**响应示例**：
```json
{
  "code": 200,
  "msg": "合成成功",
  "data": {
    "ext": "png",
    "color": "0xFEFEFE",
    "safeColor": "0xFEFEFE",
    "targetColor": "0xFF0000",
    "base64": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAA..."
  }
}
```

---

### 4. 素材图片叠加合成 (`/ffmpeg/synthesis`)

**请求方式**：`POST`
**Content-Type**：`application/json`

#### 请求参数

| 字段名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `image` | `string` | **是** | 主图 Base64 编码 |
| `material` | `string` | **是** | 本地素材图片文件名（无需写扩展名 `.png`，存放于 `images/` 目录下） |
| `x` | `number` | 否 | 叠加素材位置 X 坐标（默认 300） |
| `y` | `number` | 否 | 叠加素材位置 Y 坐标（默认 150） |
| `rotate` | `number` | 否 | 旋转角度（默认 0） |

#### 请求示例

```bash
curl -X POST http://localhost:2233/ffmpeg/synthesis \
  -H "Content-Type: application/json" \
  -d '{
    "image": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAA...",
    "material": "1",
    "x": 300,
    "y": 150,
    "rotate": 45
  }'
```

**响应示例**：
```json
{
  "code": 200,
  "msg": "合成成功",
  "data": {
    "base64": "data:image/png;base64,iVBORw0KGgoAAA..."
  }
}
```

---

### 5. 健康检查 (`/health`)

**请求方式**：`GET`

**响应示例**：
```json
{
  "status": "ok",
  "service": "chrelyonly-ffmpeg-api-go",
  "ffmpeg_path": "/usr/bin/ffmpeg"
}
```

---

## 📄 License

MIT License
