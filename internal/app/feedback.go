package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/NoelOrin/kusa/internal/ui"
)

// feedbackAPIBase 是 GitHub API 基址，测试可替换。
var feedbackAPIBase = "https://api.github.com"

// cmdListFeedback 读取仓库最近 issues 作为反馈列表。
func (a *App) cmdListFeedback(ctx context.Context) ([]ui.FeedbackItemView, error) {
	client := a.netClient
	if client == nil {
		client = http.DefaultClient
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	url := feedbackAPIBase + "/repos/NoelOrin/kusa/issues?state=all&per_page=20&sort=updated"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("app: 构造反馈请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kusa-launcher")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("app: 获取反馈列表失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("app: 读取反馈列表失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("app: 获取反馈列表失败: HTTP %d", resp.StatusCode)
	}
	var raw []struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		State   string `json:"state"`
		HTMLURL string `json:"html_url"`
		Labels  []struct {
			Name string `json:"name"`
		} `json:"labels"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("app: 解析反馈列表失败: %w", err)
	}
	out := make([]ui.FeedbackItemView, 0, len(raw))
	for _, it := range raw {
		labels := make([]string, 0, len(it.Labels))
		for _, l := range it.Labels {
			if l.Name != "" {
				labels = append(labels, l.Name)
			}
		}
		updated := int64(0)
		if t, perr := time.Parse(time.RFC3339, it.UpdatedAt); perr == nil {
			updated = t.UnixMilli()
		}
		out = append(out, ui.FeedbackItemView{
			Number: it.Number, Title: it.Title, State: it.State, URL: it.HTMLURL, Labels: labels, UpdatedAt: updated,
		})
	}
	return out, nil
}
