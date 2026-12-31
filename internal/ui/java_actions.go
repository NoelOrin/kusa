package ui

import (
	"context"
	"fmt"

	"github.com/NoelOrin/kusa/internal/ui/i18n"
)

// loadJava 在尚无结果或结果失效时异步探测 Java 运行时列表。
func (s *State) loadJava() {
	s.scanJava(false)
}

// refreshJava 强制重新探测 Java 运行时列表。
func (s *State) refreshJava() {
	s.scanJava(true)
}

// scanJava 异步探测 Java 运行时列表；已有结果或正在探测时仅在 force 下重扫。
// 以最新一次请求为准，先发后到的结果不会覆盖新列表。
func (s *State) scanJava(force bool) {
	if s.Commands.ListJava == nil {
		return
	}
	if !force && (s.javaLoading || s.javaLoaded) {
		return
	}
	s.javaLoading = true
	s.javaScanSeq++
	seq := s.javaScanSeq
	var runtimes []JavaView
	s.spawn(func(ctx context.Context) error {
		var err error
		runtimes, err = s.Commands.ListJava(ctx)
		return err
	}, func(err error) {
		if seq != s.javaScanSeq {
			return
		}
		s.javaLoading = false
		s.javaLoaded = true
		if err != nil {
			return
		}
		s.JavaRuntimes = runtimes
	})
}

// installJava 异步下载并安装指定主版本 Java，完成后刷新列表。
func (s *State) installJava(major int) {
	if s.Commands.InstallJava == nil {
		s.LastError = s.tr(i18n.ErrorActionUnavailable)
		return
	}
	if len(s.runningJavaTasks()) > 0 {
		return
	}
	s.spawn(func(ctx context.Context) error {
		_, err := s.Commands.InstallJava(ctx, major)
		return err
	}, func(err error) {
		if err == nil {
			s.refreshJava()
		}
	})
}

// addJava 选择 Java 可执行文件并加入手动列表，成功后刷新列表。
func (s *State) addJava() {
	s.invoke(func(ctx context.Context) error {
		if s.Commands.SelectFile == nil || s.Commands.AddJava == nil {
			return errActionUnavailable
		}
		path, err := s.Commands.SelectFile(ctx)
		if err != nil || path == "" {
			return err
		}
		if _, err := s.Commands.AddJava(ctx, path); err != nil {
			return err
		}
		s.refreshJava()
		return nil
	})
}

// setDefaultJava 把指定运行时设为全局默认并立即保存设置。
func (s *State) setDefaultJava(path string) {
	s.SettingsDraft.JavaPath = path
	s.saveSettings()
}

// confirmRemoveJava 弹出删除托管 Java 或移除手动 Java 的确认框。
func (s *State) confirmRemoveJava(rt JavaView) {
	var d ConfirmDialog
	if rt.Source == JavaSourceManaged {
		d = ConfirmDialog{
			Title:        s.tr(i18n.JavaDeleteTitle),
			Body:         fmt.Sprintf(s.tr(i18n.JavaDeleteBody), fmt.Sprintf("Java %d", rt.Major), rt.Path),
			ConfirmLabel: s.tr(i18n.ActionDelete),
			Level:        NoticeWarning,
		}
	} else {
		d = ConfirmDialog{
			Title:        s.tr(i18n.JavaRemoveTitle),
			Body:         fmt.Sprintf(s.tr(i18n.JavaRemoveBody), rt.Path),
			ConfirmLabel: s.tr(i18n.JavaRemove),
		}
	}
	d.OnConfirm = func() { s.removeJava(rt.Path) }
	s.askConfirm(d)
}

// removeJava 删除托管 Java 或移除手动条目，成功后刷新列表。
func (s *State) removeJava(path string) {
	s.spawn(func(ctx context.Context) error {
		if s.Commands.RemoveJava == nil {
			return errActionUnavailable
		}
		return s.Commands.RemoveJava(ctx, path)
	}, func(err error) {
		if err == nil {
			s.refreshJava()
		}
	})
}

// runningJavaTasks 返回仍在运行的 Java 下载任务列表。
func (s *State) runningJavaTasks() []TaskView {
	var tasks []TaskView
	for _, task := range s.Tasks.Tasks {
		if task.Kind == "java" && task.Status == "running" {
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// syncJavaTaskChanges 在 Java 下载任务结束时使列表失效，让安装结果及时出现在管理页。
func (s *State) syncJavaTaskChanges() {
	running := len(s.runningJavaTasks())
	if running < s.javaRunningTasks {
		s.javaLoaded = false
	}
	s.javaRunningTasks = running
}
