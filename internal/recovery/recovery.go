// Package recovery 为请求和后台任务提供统一的 panic 诊断信息。
package recovery

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"
)

// Details 只记录异常类型和调用位置，避免泄露异常原文、参数和本机目录。
func Details(cause any) slog.Attr {
	var pcs [32]uintptr
	n := runtime.Callers(3, pcs[:]) // 跳过 Callers、Details 和捕获异常的函数。
	frames := runtime.CallersFrames(pcs[:n])
	var stack strings.Builder
	for {
		frame, more := frames.Next()
		fmt.Fprintf(&stack, "%s (%s:%d)", frame.Function, filepath.Base(frame.File), frame.Line)
		if !more {
			break
		}
		stack.WriteByte('\n')
	}
	return slog.Group("panic", "type", fmt.Sprintf("%T", cause), "stack", stack.String())
}

// Run 在当前 goroutine 内捕获 panic，记录调用栈并向调用方返回错误。
// 正常返回的 error 保持不变。
func Run(logger *slog.Logger, message string, fn func() error) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			logger.Error(message, Details(cause))
			err = errors.New(message)
		}
	}()
	return fn()
}
