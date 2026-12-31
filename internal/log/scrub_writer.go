package log

import (
	"io"
	"sync"
)

// ScrubWriter 是所有启动器日志写入的统一出口：写前对每行执行脱敏。
type ScrubWriter struct {
	w    io.Writer
	home string

	mu      sync.RWMutex
	secrets []string
}

// NewScrubWriter 构造脱敏写入器。
func NewScrubWriter(w io.Writer, home string, secrets ...string) *ScrubWriter {
	return &ScrubWriter{w: w, home: home, secrets: append([]string(nil), secrets...)}
}

// SetSecrets 更新需要精确替换的机密串（如代理密码）。
func (s *ScrubWriter) SetSecrets(secrets ...string) {
	s.mu.Lock()
	s.secrets = append([]string(nil), secrets...)
	s.mu.Unlock()
}

// Write 对写入内容脱敏后转发到底层写入器。
func (s *ScrubWriter) Write(p []byte) (int, error) {
	s.mu.RLock()
	secrets := append([]string(nil), s.secrets...)
	s.mu.RUnlock()
	if _, err := s.w.Write([]byte(Scrub(string(p), s.home, secrets...))); err != nil {
		return 0, err
	}
	return len(p), nil
}
