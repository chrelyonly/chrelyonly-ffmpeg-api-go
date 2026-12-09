package main

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port               int
	MaxJSONBodySize    int64
	MaxDownloadSize    int64
	FFmpegImageTimeout time.Duration
	FFmpegVideoTimeout time.Duration
	DownloadTimeout    time.Duration
	CleanupInterval    time.Duration
	CleanupMaxAge      time.Duration
	TempDir            string
	ImageDir           string
	FFmpegPath         string
}

func loadConfig() *Config {
	return &Config{
		Port:               getEnvInt("PORT", 2233),
		MaxJSONBodySize:    getEnvInt64("MAX_JSON_BODY_SIZE", 10<<20), // 默认 10MB
		MaxDownloadSize:    getEnvInt64("MAX_DOWNLOAD_SIZE", 500<<20), // 默认 500MB
		FFmpegImageTimeout: getEnvDuration("FFMPEG_IMAGE_TIMEOUT", 30*time.Second),
		FFmpegVideoTimeout: getEnvDuration("FFMPEG_VIDEO_TIMEOUT", 5*time.Minute),
		DownloadTimeout:    getEnvDuration("DOWNLOAD_TIMEOUT", 3*time.Minute),
		CleanupInterval:    getEnvDuration("CLEANUP_INTERVAL", 5*time.Minute),
		CleanupMaxAge:      getEnvDuration("CLEANUP_MAX_AGE", 5*time.Minute),
		TempDir:            getEnvString("TEMP_DIR", ""),
		ImageDir:           getEnvString("IMAGE_DIR", ""),
		FFmpegPath:         getEnvString("FFMPEG_PATH", ""),
	}
}

func getEnvString(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvInt64(key string, defaultVal int64) int64 {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.ParseInt(val, 10, 64); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvDuration(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}
