package launch

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
)

// Process 是一个已启动的游戏进程。
type Process struct {
	cmd   *exec.Cmd
	pumps sync.WaitGroup
	// onLineMutex 让 stdout 与 stderr 的回调串行执行，调用方无需自己同步。
	onLineMutex sync.Mutex
}

// PID 返回游戏进程 PID；进程未启动时返回 0。
func (p *Process) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

// Kill 强制终止游戏进程；进程已退出时返回 nil。
func (p *Process) Kill() error {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	err := p.cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

// Start 启动命令并把输出逐行交给 onLine。
//
// 游戏输出必须实时消费：Minecraft 的输出缓冲区有限，不读会让进程阻塞。
// ctx 取消会杀掉进程。
//
// onLine 保证串行调用：stdout 与 stderr 由两个 goroutine 读取，但在本包内
// 排他地回调，调用方不必自己加锁。Wait 返回时保证所有回调都已结束。
func Start(ctx context.Context, cmd Command, dir string, env []string, onLine func(line string)) (*Process, error) {
	if cmd.Path == "" {
		return nil, fmt.Errorf("launch: 命令缺少可执行路径")
	}

	c := exec.CommandContext(ctx, cmd.Path, cmd.Args...)
	c.Dir = dir
	if len(env) > 0 {
		c.Env = env
	}

	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("launch: 获取 stdout 失败: %w", err)
	}
	stderr, err := c.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("launch: 获取 stderr 失败: %w", err)
	}

	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("launch: 启动游戏失败: %w", err)
	}

	p := &Process{cmd: c}
	p.pumps.Add(2)
	go p.pump(stdout, onLine)
	go p.pump(stderr, onLine)

	return p, nil
}

// Wait 等待进程结束与输出读完后返回其错误。
func (p *Process) Wait() error {
	// 必须先等读取 goroutine 把管道读到 EOF，再调用 cmd.Wait：
	// cmd.Wait 会关闭管道读端，提前关闭会让仍在输出的进程收到 SIGPIPE 而丢失日志。
	p.pumps.Wait()
	return p.cmd.Wait()
}

// pump 按行读取并把内容交给回调。
func (p *Process) pump(r io.Reader, onLine func(line string)) {
	defer p.pumps.Done()

	scanner := bufio.NewScanner(r)
	// 默认 64KB 行宽对 mod 的长日志不够。
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		if onLine == nil {
			continue
		}
		p.onLineMutex.Lock()
		onLine(scanner.Text())
		p.onLineMutex.Unlock()
	}
}
