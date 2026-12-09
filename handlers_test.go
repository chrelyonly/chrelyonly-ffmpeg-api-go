package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initTestConfig() {
	if cfg == nil {
		cfg = &Config{
			Port:               2233,
			MaxJSONBodySize:    10 << 20,
			MaxDownloadSize:    500 << 20,
			FFmpegImageTimeout: 30 * time.Second,
			FFmpegVideoTimeout: 5 * time.Minute,
			DownloadTimeout:    3 * time.Minute,
			CleanupInterval:    5 * time.Minute,
			CleanupMaxAge:      5 * time.Minute,
		}
	}
	if tempRoot == "" {
		tempDir, _ := os.MkdirTemp("", "ffmpeg_test_temp_*")
		tempRoot = tempDir
	}
	if imageRoot == "" {
		imgDir, _ := os.MkdirTemp("", "ffmpeg_test_img_*")
		imageRoot = imgDir
	}
	if ffmpegPath == "" {
		path, _ := exec.LookPath("ffmpeg")
		ffmpegPath = path
	}
}

func TestParseHexColor(t *testing.T) {
	tests := []struct {
		input   string
		r, g, b int
		wantErr bool
	}{
		{"0xFEFEFE", 254, 254, 254, false},
		{"#FEFEFE", 254, 254, 254, false},
		{"FEFEFE", 254, 254, 254, false},
		{"#FF0000", 255, 0, 0, false},
		{"#00FF00", 0, 255, 0, false},
		{"#0000FF", 0, 0, 255, false},
		{"invalid", 0, 0, 0, true},
		{"#12345", 0, 0, 0, true},
	}

	for _, tt := range tests {
		r, g, b, err := parseHexColor(tt.input)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseHexColor(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
			continue
		}
		if !tt.wantErr {
			if r != tt.r || g != tt.g || b != tt.b {
				t.Errorf("parseHexColor(%q) = (%d, %d, %d), want (%d, %d, %d)", tt.input, r, g, b, tt.r, tt.g, tt.b)
			}
		}
	}
}

func TestNumberValueUnmarshal(t *testing.T) {
	type Dummy struct {
		Val numberValue `json:"val"`
	}

	tests := []struct {
		jsonStr string
		wantSet bool
		wantVal float64
		wantErr bool
	}{
		{`{"val": 12.34}`, true, 12.34, false},
		{`{"val": "56.78"}`, true, 56.78, false},
		{`{"val": null}`, false, 0, false},
		{`{}`, false, 0, false},
		{`{"val": "invalid"}`, false, 0, true},
	}

	for _, tt := range tests {
		var d Dummy
		err := json.Unmarshal([]byte(tt.jsonStr), &d)
		if (err != nil) != tt.wantErr {
			t.Errorf("Unmarshal(%s) error = %v, wantErr = %v", tt.jsonStr, err, tt.wantErr)
			continue
		}
		if !tt.wantErr {
			if d.Val.set != tt.wantSet || d.Val.value != tt.wantVal {
				t.Errorf("Unmarshal(%s) = set:%v val:%v, want set:%v val:%v", tt.jsonStr, d.Val.set, d.Val.value, tt.wantSet, tt.wantVal)
			}
		}
	}
}

func TestHealthHandler(t *testing.T) {
	initTestConfig()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

func TestExtractMp3Validation(t *testing.T) {
	initTestConfig()

	// 1. GET method should fail
	reqGet := httptest.NewRequest(http.MethodGet, "/ffmpeg/extractMp3", nil)
	recGet := httptest.NewRecorder()
	extractMp3Handler(recGet, reqGet)
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405 MethodNotAllowed for GET, got %d", recGet.Code)
	}

	// 2. Empty URL should fail
	body := []byte(`{"url": ""}`)
	reqPost := httptest.NewRequest(http.MethodPost, "/ffmpeg/extractMp3", bytes.NewReader(body))
	recPost := httptest.NewRecorder()
	extractMp3Handler(recPost, reqPost)
	if recPost.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 Bad Request for empty URL, got %d", recPost.Code)
	}
}

func TestExtractMp3EndToEnd(t *testing.T) {
	initTestConfig()
	if ffmpegPath == "" {
		t.Skip("FFmpeg not found in PATH, skipping end-to-end test")
	}

	// Generate a 1-second synthetic MP4 file with audio using FFmpeg
	tempDir, err := os.MkdirTemp("", "ffmpeg_sample_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	sampleMp4 := filepath.Join(tempDir, "sample.mp4")
	cmd := exec.Command(ffmpegPath, "-y", "-f", "lavfi", "-i", "sine=frequency=1000:duration=1", "-f", "lavfi", "-i", "testsrc=duration=1:size=320x240", "-c:a", "aac", "-c:v", "libx264", sampleMp4)
	if err := cmd.Run(); err != nil {
		t.Skipf("failed to create sample MP4 with FFmpeg: %v", err)
	}

	mp4Bytes, err := os.ReadFile(sampleMp4)
	if err != nil {
		t.Fatalf("failed to read sample MP4: %v", err)
	}

	// Create a mock HTTP server to serve the sample MP4
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusOK)
		w.Write(mp4Bytes)
	}))
	defer ts.Close()

	// 1. Test binary download output mode
	reqBody := fmt.Sprintf(`{"url": "%s"}`, ts.URL)
	req := httptest.NewRequest(http.MethodPost, "/ffmpeg/extractMp3", strings.NewReader(reqBody))
	rec := httptest.NewRecorder()

	extractMp3Handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d, body: %s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "audio/mpeg" {
		t.Errorf("expected Content-Type audio/mpeg, got %s", contentType)
	}
	if rec.Body.Len() == 0 {
		t.Errorf("expected non-empty MP3 audio body")
	}

	// 2. Test JSON Base64 response mode
	reqBodyBase64 := fmt.Sprintf(`{"url": "%s", "format": "base64"}`, ts.URL)
	req2 := httptest.NewRequest(http.MethodPost, "/ffmpeg/extractMp3", strings.NewReader(reqBodyBase64))
	rec2 := httptest.NewRecorder()

	extractMp3Handler(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected status 200 for base64 mode, got %d, body: %s", rec2.Code, rec2.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Base64 string `json:"base64"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse JSON response: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("expected code 200 in JSON, got %d", resp.Code)
	}
	if !strings.HasPrefix(resp.Data.Base64, "data:audio/mp3;base64,") {
		t.Errorf("expected base64 audio prefix, got %s", resp.Data.Base64[:30])
	}
}
