package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type generateRequest struct {
	Image       string      `json:"image"`
	Color       string      `json:"color"`
	TargetColor string      `json:"targetColor"`
	Similarity  numberValue `json:"similarity"`
	Blend       numberValue `json:"blend"`
}

type synthesisRequest struct {
	Image    string      `json:"image"`
	X        numberValue `json:"x"`
	Y        numberValue `json:"y"`
	Rotate   numberValue `json:"rotate"`
	Material string      `json:"material"`
}

type extractMp3Request struct {
	URL      string `json:"url"`
	Format   string `json:"format"`
	AsBase64 bool   `json:"as_base64"`
}

// ======================================================================
// 1. 透明抠图生成 GIF 接口
// ======================================================================

func generateHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("📥 接收到透明抠图 + GIF 合成请求")

	var req generateRequest
	if err := decodeJSONBody(w, r, &req, cfg.MaxJSONBodySize); err != nil {
		log.Printf("❌ 请求解析失败: %v", err)
		if !strings.Contains(err.Error(), "请求方法不允许") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}

	if strings.TrimSpace(req.Image) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供图片"})
		return
	}

	safeColor := "0xFEFEFE"
	if safeColorPattern.MatchString(req.Color) {
		safeColor = req.Color
	}
	similarity := 0.02
	if req.Similarity.set {
		similarity = req.Similarity.value
	}
	similarity = clamp(similarity, 0, 1)

	blend := 0.0
	if req.Blend.set {
		blend = req.Blend.value
	}
	blend = clamp(blend, 0, 1)

	timeDir, err := createTimeDir(tempRoot)
	if err != nil {
		log.Printf("❌ 创建临时目录失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}
	defer os.RemoveAll(timeDir)

	ext, rawBase64, err := parseBase64Image(req.Image)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	srcFile := buildSourceFile(timeDir, ext)
	if err := saveBase64Image(rawBase64, srcFile); err != nil {
		log.Printf("❌ 保存临时图片失败: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("💾 保存临时图片: %s", srcFile)

	paletteFile := filepath.Join(timeDir, "palette.png")
	outputGIF := filepath.Join(timeDir, "output.gif")

	paletteArgs := []string{
		"-y",
		"-i", srcFile,
		"-vf", fmt.Sprintf("colorkey=%s:%s:%s,palettegen", safeColor, formatFFmpegFloat(similarity), formatFFmpegFloat(blend)),
		paletteFile,
	}
	if err := runExecCmdContext(r.Context(), ffmpegPath, cfg.FFmpegImageTimeout, paletteArgs); err != nil {
		log.Printf("❌ 合并接口失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}

	gifArgs := []string{
		"-y",
		"-i", srcFile,
		"-i", paletteFile,
		"-lavfi",
		fmt.Sprintf("colorkey=%s:%s:%s [ck]; [ck][1:v] paletteuse", safeColor, formatFFmpegFloat(similarity), formatFFmpegFloat(blend)),
		outputGIF,
	}
	if err := runExecCmdContext(r.Context(), ffmpegPath, cfg.FFmpegImageTimeout, gifArgs); err != nil {
		log.Printf("❌ 合并接口失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}

	buffer, err := os.ReadFile(outputGIF)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "合成失败：未生成 GIF 文件"})
		return
	}

	log.Printf("🎉 GIF 合成完成，返回 Base64")

	writeJSON(w, http.StatusOK, map[string]any{
		"code": 200,
		"msg":  "合成成功",
		"data": map[string]any{
			"ext":        "gif",
			"color":      safeColor,
			"similarity": similarity,
			"blend":      blend,
			"base64":     "data:image/gif;base64," + base64.StdEncoding.EncodeToString(buffer),
		},
	})
}

// ======================================================================
// 2. 图片颜色替换接口
// ======================================================================

func replaceColor(w http.ResponseWriter, r *http.Request) {
	log.Printf("📥 接收到颜色替换合成请求")

	var req generateRequest
	if err := decodeJSONBody(w, r, &req, cfg.MaxJSONBodySize); err != nil {
		log.Printf("❌ 请求解析失败: %v", err)
		if !strings.Contains(err.Error(), "请求方法不允许") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}

	if strings.TrimSpace(req.Image) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供图片"})
		return
	}

	if strings.TrimSpace(req.Color) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供Color替换前的颜色"})
		return
	}

	if strings.TrimSpace(req.TargetColor) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供TargetColor替换后的颜色"})
		return
	}

	srcR, srcG, srcB, err := parseHexColor(req.Color)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("替换前颜色格式错误: %v", err)})
		return
	}

	trgR, trgG, trgB, err := parseHexColor(req.TargetColor)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("替换后颜色格式错误: %v", err)})
		return
	}

	safeColor := req.Color
	targetColor := req.TargetColor

	timeDir, err := createTimeDir(tempRoot)
	if err != nil {
		log.Printf("❌ 创建临时目录失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}
	defer os.RemoveAll(timeDir)

	ext, rawBase64, err := parseBase64Image(req.Image)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	srcFile := buildSourceFile(timeDir, ext)
	if err := saveBase64Image(rawBase64, srcFile); err != nil {
		log.Printf("❌ 保存临时图片失败: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("💾 保存临时图片: %s", srcFile)

	outputFile := filepath.Join(timeDir, "output.png")

	tolerance := 5
	filterExpr := fmt.Sprintf(
		"format=rgb24,geq=r='if(lte(abs(r(X,Y)-%d),%d)*lte(abs(g(X,Y)-%d),%d)*lte(abs(b(X,Y)-%d),%d),%d,r(X,Y))':g='if(lte(abs(r(X,Y)-%d),%d)*lte(abs(g(X,Y)-%d),%d)*lte(abs(b(X,Y)-%d),%d),%d,g(X,Y))':b='if(lte(abs(r(X,Y)-%d),%d)*lte(abs(g(X,Y)-%d),%d)*lte(abs(b(X,Y)-%d),%d),%d,b(X,Y))'",
		srcR, tolerance, srcG, tolerance, srcB, tolerance, trgR,
		srcR, tolerance, srcG, tolerance, srcB, tolerance, trgG,
		srcR, tolerance, srcG, tolerance, srcB, tolerance, trgB,
	)

	paletteArgs := []string{
		"-y",
		"-i", srcFile,
		"-vf", filterExpr,
		"-q:v", "2",
		outputFile,
	}

	if err := runExecCmdContext(r.Context(), ffmpegPath, cfg.FFmpegImageTimeout, paletteArgs); err != nil {
		log.Printf("❌ 合并接口失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}

	buffer, err := os.ReadFile(outputFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "合成失败：未生成 PNG 文件"})
		return
	}

	log.Printf("🎉 颜色替换完成，返回 Base64")

	writeJSON(w, http.StatusOK, map[string]any{
		"code": 200,
		"msg":  "合成成功",
		"data": map[string]any{
			"ext":         "png",
			"color":       safeColor,
			"safeColor":   safeColor,
			"targetColor": targetColor,
			"paletteArgs": paletteArgs,
			"base64":      "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer),
		},
	})
}

// ======================================================================
// 3. 素材图片合成接口
// ======================================================================

func synthesisHandler(w http.ResponseWriter, r *http.Request) {
	log.Printf("📥 接收到素材图片合成请求")

	var req synthesisRequest
	if err := decodeJSONBody(w, r, &req, cfg.MaxJSONBodySize); err != nil {
		log.Printf("❌ 请求解析失败: %v", err)
		if !strings.Contains(err.Error(), "请求方法不允许") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}

	if strings.TrimSpace(req.Image) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供图片"})
		return
	}
	if strings.TrimSpace(req.Material) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供素材图片"})
		return
	}
	if !safeMaterialPattern.MatchString(req.Material) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "素材图片名称不合法"})
		return
	}

	timeDir, err := createTimeDir(tempRoot)
	if err != nil {
		log.Printf("❌ 创建临时目录失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}
	defer os.RemoveAll(timeDir)

	ext, rawBase64, err := parseBase64Image(req.Image)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	srcFile := buildSourceFile(timeDir, ext)
	if err := saveBase64Image(rawBase64, srcFile); err != nil {
		log.Printf("❌ 保存临时图片失败: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("💾 保存临时图片: %s", srcFile)

	outputFile := filepath.Join(timeDir, "output.png")

	materialExt := req.Material + ".png"
	materialSource := filepath.Join(imageRoot, materialExt)
	materialFile := filepath.Join(timeDir, materialExt)

	if err := copyMaterial(materialSource, materialFile); err != nil {
		log.Printf("❌ 复制素材图失败: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("🧩 素材已复制到: %s", materialFile)

	x := 300.0
	if req.X.set {
		x = req.X.value
	}
	y := 150.0
	if req.Y.set {
		y = req.Y.value
	}
	rotate := 0.0
	if req.Rotate.set {
		rotate = req.Rotate.value
	}

	pngArgs := []string{
		"-y",
		"-i", srcFile,
		"-i", materialFile,
		"-filter_complex",
		fmt.Sprintf("[1:v]scale=300:-1,rotate=%s:ow=rotw(iw):oh=roth(ih):c=none[wm];[0:v][wm]overlay=%s:%s",
			formatFFmpegFloat(rotate),
			formatFFmpegFloat(x),
			formatFFmpegFloat(y),
		),
		outputFile,
	}

	if err := runExecCmdContext(r.Context(), ffmpegPath, cfg.FFmpegImageTimeout, pngArgs); err != nil {
		log.Printf("❌ 合并接口失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "ffmpeg合成服务器错误" + err.Error(),
		})
		return
	}

	buffer, err := os.ReadFile(outputFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "合成失败：未生成 PNG 文件"})
		return
	}

	log.Printf("🎉 图片合成完成，返回 Base64")

	writeJSON(w, http.StatusOK, map[string]any{
		"code": 200,
		"msg":  "合成成功",
		"data": map[string]any{
			"base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer),
		},
	})
}

func copyMaterial(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("素材图片不存在")
		}
		return fmt.Errorf("读取素材图片失败: %w", err)
	}

	input, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("打开素材图片失败: %w", err)
	}
	defer input.Close()

	output, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("创建素材图片副本失败: %w", err)
	}

	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return fmt.Errorf("复制素材图片失败: %w", err)
	}

	if err := output.Close(); err != nil {
		return fmt.Errorf("关闭素材图片副本失败: %w", err)
	}

	return nil
}

// ======================================================================
// 4. MP4 提取 MP3 音频接口
// 核心命令: ffmpeg -i input.mp4 -vn -codec:a libmp3lame -q:a 2 output.mp3
// ======================================================================

func extractMp3Handler(w http.ResponseWriter, r *http.Request) {
	log.Printf("📥 接收到 MP4 提取 MP3 请求")

	var req extractMp3Request
	if err := decodeJSONBody(w, r, &req, cfg.MaxJSONBodySize); err != nil {
		log.Printf("❌ 请求解析失败: %v", err)
		if !strings.Contains(err.Error(), "请求方法不允许") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}

	if strings.TrimSpace(req.URL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "没有提供视频 URL (url 不能为空)"})
		return
	}

	timeDir, err := createTimeDir(tempRoot)
	if err != nil {
		log.Printf("❌ 创建临时目录失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "创建临时处理目录失败: " + err.Error(),
		})
		return
	}
	defer os.RemoveAll(timeDir)

	inputFile := filepath.Join(timeDir, "input.mp4")
	outputFile := filepath.Join(timeDir, "output.mp3")

	if err := downloadFile(r.Context(), req.URL, inputFile, cfg.DownloadTimeout, cfg.MaxDownloadSize); err != nil {
		log.Printf("❌ 下载视频文件失败: %v", err)
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"code":  400,
			"error": "下载视频失败: " + err.Error(),
		})
		return
	}

	// 执行核心命令: ffmpeg -i input.mp4 -vn -codec:a libmp3lame -q:a 2 output.mp3
	ffmpegArgs := []string{
		"-y",
		"-i", inputFile,
		"-vn",
		"-codec:a", "libmp3lame",
		"-q:a", "2",
		outputFile,
	}

	if err := runExecCmdContext(r.Context(), ffmpegPath, cfg.FFmpegVideoTimeout, ffmpegArgs); err != nil {
		log.Printf("❌ 转换 MP3 失败: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "音频提取失败: " + err.Error(),
		})
		return
	}

	fi, err := os.Stat(outputFile)
	if err != nil || fi.Size() == 0 {
		log.Printf("❌ 未生成有效的 MP3 文件")
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"code": 500,
			"msg":  "音频转换失败：未生成有效的 MP3 文件",
		})
		return
	}

	// 判断是否需要 Base64 JSON 响应模式
	wantBase64 := strings.EqualFold(req.Format, "base64") || req.AsBase64 || strings.Contains(r.Header.Get("Accept"), "application/json")

	if wantBase64 {
		buffer, err := os.ReadFile(outputFile)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取生成 MP3 文件失败"})
			return
		}

		log.Printf("🎉 MP3 提取完成，以 Base64 JSON 返回 (%d 字节)", len(buffer))
		writeJSON(w, http.StatusOK, map[string]any{
			"code": 200,
			"msg":  "提取 MP3 成功",
			"data": map[string]any{
				"ext":      "mp3",
				"filename": "output.mp3",
				"size":     fi.Size(),
				"base64":   "data:audio/mp3;base64," + base64.StdEncoding.EncodeToString(buffer),
			},
		})
		return
	}

	// 默认返回 MP3 二进制文件流
	audioFile, err := os.Open(outputFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "打开生成 MP3 文件失败"})
		return
	}
	defer audioFile.Close()

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Disposition", `attachment; filename="output.mp3"`)
	w.Header().Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	w.WriteHeader(http.StatusOK)

	if _, err := io.Copy(w, audioFile); err != nil {
		log.Printf("⚠ 发送 MP3 文件数据流时发生异常: %v", err)
	} else {
		log.Printf("🎉 MP3 提取完成，流式文件传输成功 (%d 字节)", fi.Size())
	}
}

// ======================================================================
// 5. 健康检查接口
// ======================================================================

func healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"service":     "chrelyonly-ffmpeg-api-go",
		"ffmpeg_path": ffmpegPath,
	})
}
