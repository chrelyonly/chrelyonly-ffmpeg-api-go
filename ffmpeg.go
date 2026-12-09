package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func resolveFFmpegPath(baseDir, customPath string) (string, error) {
	if customPath != "" {
		if info, err := os.Stat(customPath); err == nil && !info.IsDir() {
			return customPath, nil
		}
	}

	candidates := []string{
		filepath.Join(baseDir, "ffmpeg.exe"),
		filepath.Join(baseDir, "ffmpeg"),
		filepath.Join(".", "ffmpeg.exe"),
		filepath.Join(".", "ffmpeg"),
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}

	pathFromEnv, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", err
	}
	return pathFromEnv, nil
}

func runExecCmdContext(parentCtx context.Context, ffmpegPath string, timeout time.Duration, args []string) error {
	log.Printf("▶ 执行 FFmpeg 命令: %s %s", ffmpegPath, strings.Join(args, " "))

	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if out := strings.TrimSpace(stdout.String()); out != "" {
		log.Printf("📄 stdout: %s", out)
	}
	if errText := strings.TrimSpace(stderr.String()); errText != "" {
		log.Printf("⚠ stderr: %s", errText)
	}

	if ctx.Err() == context.DeadlineExceeded {
		log.Printf("❌ FFmpeg 命令执行超时 (%v)", timeout)
		return fmt.Errorf("执行 FFmpeg 超时 (%v)", timeout)
	}

	if err == nil {
		log.Printf("✅ FFmpeg 命令执行完成")
		return nil
	}
	log.Printf("❌ FFmpeg 命令执行失败: %v", err)
	return err
}
