package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

var (
	cfg        *Config
	tempRoot   string
	imageRoot  string
	ffmpegPath string
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	cfg = loadConfig()

	baseDir, err := getBaseDir()
	if err != nil {
		log.Fatalf("❌ 获取程序目录失败: %v", err)
	}

	if cfg.TempDir != "" {
		tempRoot = cfg.TempDir
	} else {
		tempRoot = filepath.Join(baseDir, "temp")
	}

	if cfg.ImageDir != "" {
		imageRoot = cfg.ImageDir
	} else {
		imageRoot = filepath.Join(baseDir, "images")
	}

	if err := os.MkdirAll(tempRoot, 0o755); err != nil {
		log.Fatalf("❌ 创建临时文件根目录失败: %v", err)
	}
	log.Printf("📂 临时文件根目录: %s", tempRoot)

	if err := os.MkdirAll(imageRoot, 0o755); err != nil {
		log.Fatalf("❌ 创建合成图片根目录失败: %v", err)
	}
	log.Printf("📂 合成图片根目录: %s", imageRoot)

	ffmpegPath, err = resolveFFmpegPath(baseDir, cfg.FFmpegPath)
	if err != nil {
		log.Fatalf("❌ 未找到 ffmpeg 可执行文件: %v", err)
	}
	log.Printf("🎬 FFmpeg 可执行文件: %s", ffmpegPath)

	startCleanupTicker(tempRoot, cfg.CleanupInterval, cfg.CleanupMaxAge)
	startCleanupTicker(imageRoot, cfg.CleanupInterval, cfg.CleanupMaxAge)

	mux := http.NewServeMux()
	mux.HandleFunc("/ffmpeg/replaceColor", replaceColor)
	mux.HandleFunc("/ffmpeg/generate", generateHandler)
	mux.HandleFunc("/ffmpeg/synthesis", synthesisHandler)
	mux.HandleFunc("/ffmpeg/extractMp3", extractMp3Handler)
	mux.HandleFunc("/ffmpeg/mp4ToMp3", extractMp3Handler) // 别名支持
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/ping", healthHandler)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      6 * time.Minute, // 允许大音频下载传输
		IdleTimeout:       120 * time.Second,
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("🚀 Server running at http://localhost:%d", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("❌ 启动服务器失败: %v", err)
		}
	}()

	<-stopChan
	log.Printf("🛑 收到终止信号，正在优雅关闭服务器...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("❌ 服务器关闭异常: %v", err)
	} else {
		log.Printf("✅ 服务器已安全关闭")
	}
}
