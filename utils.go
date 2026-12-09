package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	imageDataURLPattern = regexp.MustCompile(`^data:(image/[a-zA-Z0-9.+-]+);base64,(.+)$`)
	safeColorPattern    = regexp.MustCompile(`^(?:0x|0X|#)?[0-9A-Fa-f]{6}$`)
	safeMaterialPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

type numberValue struct {
	set   bool
	value float64
}

func (n *numberValue) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) || len(data) == 0 {
		return nil
	}

	var floatVal float64
	if err := json.Unmarshal(data, &floatVal); err == nil {
		n.set = true
		n.value = floatVal
		return nil
	}

	var stringVal string
	if err := json.Unmarshal(data, &stringVal); err == nil {
		stringVal = strings.TrimSpace(stringVal)
		if stringVal == "" {
			return nil
		}

		parsed, parseErr := strconv.ParseFloat(stringVal, 64)
		if parseErr != nil {
			return fmt.Errorf("数字字段格式不正确: %s", stringVal)
		}

		n.set = true
		n.value = parsed
		return nil
	}

	return errors.New("数字字段必须是数字或数字字符串")
}

func getBaseDir() (string, error) {
	wd, err := os.Getwd()
	if err == nil {
		if _, statErr := os.Stat(filepath.Join(wd, "go.mod")); statErr == nil {
			return wd, nil
		}
	}

	exePath, exeErr := os.Executable()
	if exeErr != nil {
		return "", exeErr
	}
	return filepath.Dir(exePath), nil
}

func getCurrentTimeDir() string {
	return time.Now().Format("200601021504")
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	return hex.EncodeToString(b[:])
}

func saveBase64Image(base64Payload, filePath string) error {
	log.Printf("💾 保存 Base64 图片到: %s", filePath)

	buffer, err := base64.StdEncoding.DecodeString(base64Payload)
	if err != nil {
		return fmt.Errorf("Base64 图片解码失败: %w", err)
	}

	if err := os.WriteFile(filePath, buffer, 0o644); err != nil {
		return fmt.Errorf("写入图片文件失败: %w", err)
	}

	return nil
}

func createTimeDir(root string) (string, error) {
	dir := filepath.Join(root, getCurrentTimeDir()+"_"+newRequestID())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	log.Printf("📂 临时文件目录: %s", dir)
	return dir, nil
}

func parseBase64Image(image string) (ext string, rawBase64 string, err error) {
	if image == "" {
		return "", "", errors.New("没有提供图片")
	}

	ext = "png"
	rawBase64 = image

	match := imageDataURLPattern.FindStringSubmatch(image)
	if len(match) == 3 {
		mimeType := strings.ToLower(match[1])
		ext = mimeType[strings.LastIndex(mimeType, "/")+1:]
		ext = strings.ReplaceAll(ext, "+xml", "")
		rawBase64 = match[2]
	}

	return ext, rawBase64, nil
}

func parseHexColor(hexStr string) (int, int, int, error) {
	hexStr = strings.TrimSpace(hexStr)
	hexStr = strings.TrimPrefix(hexStr, "0x")
	hexStr = strings.TrimPrefix(hexStr, "0X")
	hexStr = strings.TrimPrefix(hexStr, "#")
	if len(hexStr) != 6 {
		return 0, 0, 0, fmt.Errorf("无效的十六进制颜色格式: %s", hexStr)
	}

	val, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("十六进制颜色解析失败: %w", err)
	}

	r := int((val >> 16) & 0xFF)
	g := int((val >> 8) & 0xFF)
	b := int(val & 0xFF)

	return r, g, b, nil
}

func clamp(value, minValue, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func formatFFmpegFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("❌ 响应写入失败: %v", err)
	}
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"code": http.StatusMethodNotAllowed,
			"msg":  "请求方法不允许",
		})
		return errors.New("请求方法不允许")
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求体不能为空")
		}
		return fmt.Errorf("JSON 解析失败: %w", err)
	}

	return nil
}

func buildSourceFile(timeDir, ext string) string {
	return filepath.Join(timeDir, newRequestID()+"."+ext)
}

func cleanOldDirs(baseDir string, maxAge time.Duration) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		log.Printf("❌ 清理旧目录失败: %v", err)
		return
	}

	now := time.Now()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		fullPath := filepath.Join(baseDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			log.Printf("⚠ 获取目录信息失败，跳过: %s, err=%v", fullPath, err)
			continue
		}

		if now.Sub(info.ModTime()) <= maxAge {
			continue
		}

		if err := os.RemoveAll(fullPath); err != nil {
			log.Printf("⚠ 删除旧目录失败: %s, err=%v", fullPath, err)
			continue
		}

		log.Printf("🗑 删除旧目录: %s", fullPath)
	}
}

func startCleanupTicker(baseDir string, interval, maxAge time.Duration) {
	cleanOldDirs(baseDir, maxAge)

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			log.Printf("⏰ 定时清理旧目录任务启动: %s", baseDir)
			cleanOldDirs(baseDir, maxAge)
		}
	}()
}
