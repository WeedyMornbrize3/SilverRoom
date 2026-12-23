// internal/model/todo.go
//
// 待办数据模型：Todo 及创建/更新请求与统计 DTO。
// 关联：internal/database/sql_service.go、internal/service/todo_service.go。

package model

import (
	"time"
)

// Todo 是待办列表的一条记录。
type Todo struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Completed   bool   `json:"completed"`
	// SortOrder 自定义排序值：越小越靠前（0,1,2...；新建为 MIN-1，出现在最上面）
	SortOrder int64     `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// CreateTodoDTO 是创建待办的请求参数。
type CreateTodoDTO struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// UpdateTodoDTO 是更新待办的请求参数，未指定的字段为 nil 表示不修改。
type UpdateTodoDTO struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Completed   *bool   `json:"completed,omitempty"`
}

// TodoStats 是待办总数、已完成数与未完成数。
type TodoStats struct {
	Total     int64 `json:"total"`
	Completed int64 `json:"completed"`
	Pending   int64 `json:"pending"`
}
