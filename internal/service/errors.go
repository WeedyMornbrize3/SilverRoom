// internal/service/errors.go
//
// 服务层共享的 sentinel error。
package service

import "errors"

// ErrNotImplemented 表示接口已预留但尚未实现。
var ErrNotImplemented = errors.New("暂未实现")
