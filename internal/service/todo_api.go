// internal/service/todo_api.go
//
// TodoService 的对外接口声明（Wails 绑定与前端调用的契约）；实现在同包其他文件。

package service

import (
	"context"

	"SilverRoom/internal/model"
)

// TodoApi 是 TodoService 对外暴露的方法集合。
type TodoApi interface {
	Create(ctx context.Context, dto model.CreateTodoDTO) (*model.Todo, error)
	Delete(ctx context.Context, id int64) error
	DeleteAll(ctx context.Context) error
	DeleteByIDs(ctx context.Context, ids []int64) error
	GetAll(ctx context.Context) ([]model.Todo, error)
	GetByID(ctx context.Context, id int64) (*model.Todo, error)
	GetByStatus(ctx context.Context, completed bool) ([]model.Todo, error)
	GetStats(ctx context.Context) (model.TodoStats, error)
	Reorder(ctx context.Context, ids []int64) error
	ToggleComplete(ctx context.Context, id int64) (*model.Todo, error)
	Update(ctx context.Context, id int64, dto model.UpdateTodoDTO) (*model.Todo, error)
}

var _ TodoApi = (*TodoService)(nil)
