// Package faceclient Python face-service (InsightFace + MiniFASNetV2) bilan ishlaydi:
// rasm yuboriladi, embeding, sifat tekshiruvi, anti-spoofing natijasi va 1:N moslik qaytadi.
package faceclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

type Quality struct {
	Detected   bool     `json:"detected"`
	Pass       bool     `json:"pass"`
	Reasons    []string `json:"reasons"`
	Faces      int      `json:"faces"`
	Score      float64  `json:"score"`
	Blur       float64  `json:"blur"`
	Brightness float64  `json:"brightness"`
	FaceRatio  float64  `json:"face_ratio"`
	Yaw        float64  `json:"yaw"`
	Pitch      float64  `json:"pitch"`
	Roll       float64  `json:"roll"`
}

type Spoof struct {
	Checked bool    `json:"checked"`
	Real    bool    `json:"real"`
	Score   float64 `json:"score"`
}

type Match struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

type Result struct {
	OK        bool       `json:"ok"`
	Quality   Quality    `json:"quality"`
	Spoof     Spoof      `json:"spoof"`
	Embedding []float64  `json:"embedding"`
	Match     *Match     `json:"match"`
}

type Candidate struct {
	ID        string    `json:"id"`
	Embedding []float64 `json:"embedding"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Analyze rasmni tahlil qiladi. candidates bo'sh bo'lsa faqat embeding/sifat qaytadi.
// mode: "verify" — kirish/qabul qilish (anti-spoofing majburiy); "enroll" — ro'yxatdan o'tkazish (etalon rasm).
func (cl *Client) Analyze(ctx context.Context, img []byte, candidates []Candidate, mode string) (*Result, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", "face.jpg")
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(img); err != nil {
		return nil, err
	}
	if mode != "" {
		if err := w.WriteField("mode", mode); err != nil {
			return nil, err
		}
	}
	if len(candidates) > 0 {
		b, err := json.Marshal(candidates)
		if err != nil {
			return nil, err
		}
		if err := w.WriteField("candidates", string(b)); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cl.BaseURL+"/analyze", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := cl.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("face-service javob bermayapti: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Detail != "" {
			return nil, fmt.Errorf("face-service xatosi: %s", e.Detail)
		}
		return nil, fmt.Errorf("face-service xatosi (HTTP %d)", resp.StatusCode)
	}
	var res Result
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("face-service javobi o'qilmadi: %w", err)
	}
	return &res, nil
}

// Health servis holatini tekshiradi (admin sahifasi uchun).
func (cl *Client) Health(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cl.BaseURL+"/health", nil)
	if err != nil {
		return nil, err
	}
	resp, err := cl.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var m map[string]any
	err = json.NewDecoder(resp.Body).Decode(&m)
	return m, err
}