// internal/service/library_collection.go
//
// 收藏库（手动收藏）与首页陈列架的服务层入口：新建 / 重命名 / 删除 / 成员维护 / 视图设置 /
// 首页陈列架与首页视图设置。持久化见 internal/database/collection_repo.go。

package service

import (
	"context"
	"errors"
	"strings"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/model"
)

// HomeShelfCreateRequest 是「添加新陈列架」的入参：
// CollectionID >= 0 表示绑定已有收藏库（0 = 我的游戏）；NewCollectionName 非空表示新建收藏库并创建陈列架。
type HomeShelfCreateRequest struct {
	CollectionID      int64  `json:"collectionId"`
	NewCollectionName string `json:"newCollectionName"`
}

func (s *LibraryService) requireCollectionDB() error {
	if s == nil || s.DB == nil {
		return errors.New("数据库未就绪")
	}
	return nil
}

// ListCollections 列出全部收藏库（每个库带成员键）。
func (s *LibraryService) ListCollections(ctx context.Context) ([]model.LibraryCollection, error) {
	if err := s.requireCollectionDB(); err != nil {
		return nil, err
	}
	return s.DB.ListCollections(ctx)
}

// CreateCollection 新建一个手动收藏库。
func (s *LibraryService) CreateCollection(ctx context.Context, name string) (model.LibraryCollection, error) {
	if err := s.requireCollectionDB(); err != nil {
		return model.LibraryCollection{}, err
	}
	item, err := s.DB.CreateCollection(ctx, name)
	if err != nil {
		applog.Warn("collection", "新建收藏库失败: name=%q err=%v", name, err)
		return item, err
	}
	applog.Info("collection", "新建收藏库: id=%d name=%s", item.ID, item.Name)
	return item, nil
}

// RenameCollection 重命名收藏库。
func (s *LibraryService) RenameCollection(ctx context.Context, id int64, name string) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.RenameCollection(ctx, id, name); err != nil {
		applog.Warn("collection", "重命名收藏库失败: id=%d name=%q err=%v", id, name, err)
		return err
	}
	applog.Info("collection", "重命名收藏库: id=%d name=%s", id, name)
	return nil
}

// DeleteCollection 删除收藏库（成员关系与绑定它的首页陈列架一起删除）。
func (s *LibraryService) DeleteCollection(ctx context.Context, id int64) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.DeleteCollection(ctx, id); err != nil {
		applog.Warn("collection", "删除收藏库失败: id=%d err=%v", id, err)
		return err
	}
	applog.Info("collection", "删除收藏库: id=%d", id)
	return nil
}

// SetCollectionWorkKeys 用给定成员键整份替换收藏库成员。
func (s *LibraryService) SetCollectionWorkKeys(ctx context.Context, id int64, keys []string) (model.LibraryCollection, error) {
	if err := s.requireCollectionDB(); err != nil {
		return model.LibraryCollection{}, err
	}
	item, err := s.DB.SetCollectionWorkKeys(ctx, id, keys)
	if err != nil {
		applog.Warn("collection", "保存收藏库成员失败: id=%d err=%v", id, err)
		return item, err
	}
	applog.Info("collection", "保存收藏库成员: id=%d name=%s count=%d", item.ID, item.Name, len(item.WorkKeys))
	return item, nil
}

// UpdateCollectionView 保存收藏库的排序方式、陈列形式与折叠状态。
func (s *LibraryService) UpdateCollectionView(ctx context.Context, id int64, sortKey, sortOrder, displayForm string, collapsed bool) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.UpdateCollectionView(ctx, id, sortKey, sortOrder, displayForm, collapsed); err != nil {
		applog.Warn("collection", "保存收藏库视图失败: id=%d err=%v", id, err)
		return err
	}
	applog.Debug("collection", "保存收藏库视图: id=%d sort=%s/%s display=%s collapsed=%v", id, sortKey, sortOrder, displayForm, collapsed)
	return nil
}

// ListHomeShelves 列出首页陈列架。
func (s *LibraryService) ListHomeShelves(ctx context.Context) ([]model.LibraryHomeShelf, error) {
	if err := s.requireCollectionDB(); err != nil {
		return nil, err
	}
	return s.DB.ListHomeShelves(ctx)
}

// CreateHomeShelf 在首页添加一个陈列架：绑定已有收藏库，或新建收藏库并绑定。
func (s *LibraryService) CreateHomeShelf(ctx context.Context, req HomeShelfCreateRequest) (model.LibraryHomeShelf, error) {
	if err := s.requireCollectionDB(); err != nil {
		return model.LibraryHomeShelf{}, err
	}
	var (
		shelf model.LibraryHomeShelf
		err   error
	)
	if name := strings.TrimSpace(req.NewCollectionName); name != "" {
		shelf, err = s.DB.CreateHomeShelfWithCollection(ctx, name)
	} else if req.CollectionID >= 0 {
		shelf, err = s.DB.CreateHomeShelfForCollection(ctx, req.CollectionID)
	} else {
		return model.LibraryHomeShelf{}, errors.New("请选择收藏库或填写新收藏库名称")
	}
	if err != nil {
		applog.Warn("collection", "添加陈列架失败: collectionId=%d name=%q err=%v", req.CollectionID, req.NewCollectionName, err)
		return shelf, err
	}
	applog.Info("collection", "添加陈列架: id=%d collectionId=%d name=%s", shelf.ID, shelf.CollectionID, req.NewCollectionName)
	return shelf, nil
}

// ReorderHomeShelves 按给定 id 顺序重排首页陈列架。
func (s *LibraryService) ReorderHomeShelves(ctx context.Context, ids []int64) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.ReorderHomeShelves(ctx, ids); err != nil {
		applog.Warn("collection", "保存陈列架顺序失败: err=%v", err)
		return err
	}
	applog.Info("collection", "保存陈列架顺序: %v", ids)
	return nil
}

// UpdateHomeShelf 保存首页陈列架设置。
func (s *LibraryService) UpdateHomeShelf(ctx context.Context, shelf model.LibraryHomeShelf) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.UpdateHomeShelf(ctx, shelf); err != nil {
		applog.Warn("collection", "保存陈列架失败: id=%d err=%v", shelf.ID, err)
		return err
	}
	return nil
}

// DeleteHomeShelf 删除首页陈列架（保留收藏库）。
func (s *LibraryService) DeleteHomeShelf(ctx context.Context, id int64) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.DeleteHomeShelf(ctx, id); err != nil {
		return err
	}
	applog.Info("collection", "删除陈列架: id=%d", id)
	return nil
}

// GetHomeView 读取首页视图设置。
func (s *LibraryService) GetHomeView(ctx context.Context) (model.LibraryHomeView, error) {
	if err := s.requireCollectionDB(); err != nil {
		return model.LibraryHomeView{}, err
	}
	return s.DB.GetHomeView(ctx)
}

// SetHomeView 保存首页视图设置。
func (s *LibraryService) SetHomeView(ctx context.Context, view model.LibraryHomeView) error {
	if err := s.requireCollectionDB(); err != nil {
		return err
	}
	if err := s.DB.SetHomeView(ctx, view); err != nil {
		applog.Warn("collection", "保存首页视图失败: %v", err)
		return err
	}
	applog.Debug("collection", "保存首页视图: display=%s sort=%s/%s allSort=%s/%s", view.DisplayForm, view.SortKey, view.SortOrder, view.AllSortKey, view.AllSortOrder)
	return nil
}
