package store

import (
	"context"
	"testing"
	"time"

	"go02-neighbor-help/internal/model"
)

// TestCreateReviewReturnTagsIsolation 验证 CreateReview 返回值的 Tags 与
// 存储内部状态隔离：调用方修改返回值 Tags 不会经由共享底层数组污染存储，
// 重新查询时标签保持原样。
func TestCreateReviewReturnTagsIsolation(t *testing.T) {
	mem := NewMemoryStore(time.Now, nil)
	ctx := context.Background()

	r, err := mem.CreateReview(ctx, model.Review{
		TaskID: "t1", FromUserID: "u1", ToUserID: "u2",
		Score: 5, Tags: []string{"kind", "punctual"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 调用方篡改返回结果的标签列表。
	r.Tags[0] = "rude"
	r.Tags[1] = "late"
	if cap(r.Tags) >= 3 {
		// 试图越界扩容写入（模拟 append 后的修改）。
		r.Tags = append(r.Tags[:2], "unfinished")
	}

	stored, err := mem.GetReview(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Tags) != 2 || stored.Tags[0] != "kind" || stored.Tags[1] != "punctual" {
		t.Fatalf("stored tags polluted via return value alias: got %v want [kind punctual]", stored.Tags)
	}
}

// TestListReviewsByTaskTagsIsolation 验证 ListReviewsByTask 返回的每条评价的
// Tags 与存储隔离：修改返回切片中的标签不会污染存储，重新查询结果保持不变。
func TestListReviewsByTaskTagsIsolation(t *testing.T) {
	mem := NewMemoryStore(time.Now, nil)
	ctx := context.Background()

	r, err := mem.CreateReview(ctx, model.Review{
		TaskID: "t2", FromUserID: "u3", ToUserID: "u4",
		Score: 5, Tags: []string{"kind", "reliable"},
	})
	if err != nil {
		t.Fatal(err)
	}

	items, err := mem.ListReviewsByTask(ctx, "t2")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 review, got %d", len(items))
	}
	// 篡改查询结果里的标签，甚至塞入与星级不匹配的非法标签。
	items[0].Tags[0] = "late"
	items[0].Tags[1] = "rude"

	stored, err := mem.GetReview(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Tags[0] != "kind" || stored.Tags[1] != "reliable" {
		t.Fatalf("stored tags polluted via list result alias: got %v want [kind reliable]", stored.Tags)
	}
}

// TestGetReviewByTaskFromTagsIsolation 验证 GetReviewByTaskFrom 返回值的 Tags
// 与存储隔离。
func TestGetReviewByTaskFromTagsIsolation(t *testing.T) {
	mem := NewMemoryStore(time.Now, nil)
	ctx := context.Background()

	_, err := mem.CreateReview(ctx, model.Review{
		TaskID: "t3", FromUserID: "u5", ToUserID: "u6",
		Score: 4, Tags: []string{"punctual"},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := mem.GetReviewByTaskFrom(ctx, "t3", "u5")
	if err != nil {
		t.Fatal(err)
	}
	got.Tags[0] = "rude"

	stored, err := mem.GetReviewByTaskFrom(ctx, "t3", "u5")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Tags[0] != "punctual" {
		t.Fatalf("stored tag polluted via get result alias: got %q want punctual", stored.Tags[0])
	}
}

// TestListReviewsToUserTagsIsolation 验证 ListReviewsToUser 返回值的 Tags
// 与存储隔离。
func TestListReviewsToUserTagsIsolation(t *testing.T) {
	mem := NewMemoryStore(time.Now, nil)
	ctx := context.Background()

	_, err := mem.CreateReview(ctx, model.Review{
		TaskID: "t4", FromUserID: "u7", ToUserID: "u8",
		Score: 5, Tags: []string{"kind", "communicative"},
	})
	if err != nil {
		t.Fatal(err)
	}

	items, err := mem.ListReviewsToUser(ctx, "u8")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 review, got %d", len(items))
	}
	items[0].Tags[0] = "unfinished"

	stored, err := mem.GetReviewByTaskFrom(ctx, "t4", "u7")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Tags[0] != "kind" {
		t.Fatalf("stored tag polluted via list-to-user result alias: got %q want kind", stored.Tags[0])
	}
}

// TestUpdateReviewReturnTagsIsolation 验证 UpdateReview 返回值的 Tags 与存储
// 隔离：修改返回值不会回写到存储。
func TestUpdateReviewReturnTagsIsolation(t *testing.T) {
	mem := NewMemoryStore(time.Now, nil)
	ctx := context.Background()

	r, err := mem.CreateReview(ctx, model.Review{
		TaskID: "t5", FromUserID: "u9", ToUserID: "u10",
		Score: 5, Tags: []string{"kind"},
	})
	if err != nil {
		t.Fatal(err)
	}

	r.Comment = "很热心"
	updated, err := mem.UpdateReview(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	updated.Tags[0] = "late"

	stored, err := mem.GetReview(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Tags[0] != "kind" {
		t.Fatalf("stored tag polluted via update result alias: got %q want kind", stored.Tags[0])
	}
}

// TestReviewTagsIsolationRoundTrip 验证经由 FileStore 落盘再加载后，Tags 仍与
// 返回值隔离（加载路径 ReplaceAll 重建的记录同样不能与查询结果共享底层数组）。
func TestReviewTagsIsolationRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/store.json"
	fs, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	created, err := fs.Store().CreateReview(ctx, model.Review{
		TaskID: "t6", FromUserID: "u11", ToUserID: "u12",
		Score: 5, Tags: []string{"kind", "punctual", "reliable"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Flush(); err != nil {
		t.Fatal(err)
	}

	fs2, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs2.Store().GetReview(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 篡改重新加载后的查询结果，应不影响存储内部状态。
	got.Tags[0] = "rude"
	got.Tags[1] = "late"
	got.Tags[2] = "unfinished"

	stored, err := fs2.Store().GetReview(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Tags[0] != "kind" || stored.Tags[1] != "punctual" || stored.Tags[2] != "reliable" {
		t.Fatalf("stored tags polluted after reload: got %v want [kind punctual reliable]", stored.Tags)
	}
}
