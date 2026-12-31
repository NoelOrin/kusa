package ui

import (
	"sync"

	"github.com/egoist/mygo/ui"
	lobetheme "github.com/lobehub/lobe-mygo/pkg/theme"
)

// frameTokens 缓存当前帧的主题 token。
// lobe-mygo 的 TokensOf 每次都会拷贝一整份 Tokens（约 190 个字段），
// 而视图每帧有大量组件读取 token；每帧只取一次即可把几十次拷贝降为一次。
var frameTokens struct {
	mu  sync.Mutex
	ctx *ui.Context
	tk  *lobetheme.Tokens
}

// beginFrameTokens 在每帧应用主题后刷新 token 缓存，并返回当前帧的 token。
func beginFrameTokens(c *ui.Context) *lobetheme.Tokens {
	tk := lobetheme.TokensOf(c)
	frameTokens.mu.Lock()
	frameTokens.ctx, frameTokens.tk = c, tk
	frameTokens.mu.Unlock()
	return tk
}

// tokens 返回当前帧缓存的 token；不在 View 帧内（如单测直接调用子视图）时实时读取。
func tokens(c *ui.Context) *lobetheme.Tokens {
	frameTokens.mu.Lock()
	if frameTokens.ctx == c && frameTokens.tk != nil {
		tk := frameTokens.tk
		frameTokens.mu.Unlock()
		return tk
	}
	frameTokens.mu.Unlock()
	return lobetheme.TokensOf(c)
}
