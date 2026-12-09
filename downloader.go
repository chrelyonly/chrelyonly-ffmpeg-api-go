package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"
)

func downloadFile(ctx context.Context, fileURL string, destPath string, timeout time.Duration, maxBytes int64) error {
	parsedURL, err := url.Parse(fileURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return fmt.Errorf("无效的下载 URL: %s (仅支持 http/https 协议)", fileURL)
	}

	log.Printf("📥 开始下载资源: %s -> %s", fileURL, destPath)

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fileURL, nil)
	if err != nil {
		return fmt.Errorf("创建下载请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	client := &http.Client{
		Timeout: timeout,
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下载视频网络请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载视频失败, HTTP 响应状态码: %d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("创建本地视频文件失败: %w", err)
	}
	defer out.Close()

	reader := io.LimitReader(resp.Body, maxBytes+1)
	written, err := io.Copy(out, reader)
	if err != nil {
		return fmt.Errorf("保存视频文件失败: %w", err)
	}

	if written > maxBytes {
		os.Remove(destPath)
		return fmt.Errorf("视频文件超过最大允许大小 (%d MB)", maxBytes/(1024*1024))
	}

	log.Printf("✅ 视频资源下载完成, 大小: %d 字节", written)
	return nil
}
