package ui

import (
	"context"
	"strings"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// loadAnnouncement 在后台拉取公告；失败时清空文本，页面回退到静态文案。
func (s *State) loadAnnouncement(force bool) {
	if s.Commands.FetchAnnouncement == nil || s.announcementLoading {
		return
	}
	if s.announcementLoaded && !force {
		return
	}
	s.announcementLoading = true
	var text string
	s.spawn(func(ctx context.Context) error {
		value, err := s.Commands.FetchAnnouncement(ctx)
		if err == nil {
			text = strings.TrimSpace(value)
		}
		return nil
	}, func(error) {
		s.announcementLoading = false
		s.announcementLoaded = true
		s.Announcement = text
	})
}

// refreshAnnouncement 强制重新拉取公告（仍使用磁盘缓存兜底）。
func (s *State) refreshAnnouncement() {
	s.loadAnnouncement(true)
}

// announcementText 返回公告卡正文：有远端内容用远端，否则回退静态文案。
func (s *State) announcementText() string {
	if strings.TrimSpace(s.Announcement) != "" {
		return s.Announcement
	}
	return s.tr(i18n.HomeAnnouncementBody)
}
