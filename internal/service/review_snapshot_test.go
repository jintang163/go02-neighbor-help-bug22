package service_test

import (
	"context"
	"testing"

	"go02-neighbor-help/internal/model"
)

func TestReviewResultMutationDoesNotChangeStoredReview(t *testing.T) {
	ctx := context.Background()
	_, svc, _ := setup(t)
	requester := mustUser(t, ctx, svc, "review_requester")
	helper := mustUser(t, ctx, svc, "review_helper")

	post, err := svc.Post.Create(ctx, requester, model.PostInput{
		Type: model.PostRequest, Category: model.CategoryDelivery, Urgency: model.UrgencyNormal,
		Title: "评价快照隔离", Content: "完成互助后验证评价结果不会污染持久状态", Publish: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := svc.Match.Apply(ctx, helper, post.ID, model.ApplyInput{})
	if err != nil {
		t.Fatal(err)
	}
	task, err := svc.Match.Accept(ctx, requester, app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Task.ConfirmStart(ctx, requester, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Task.ConfirmStart(ctx, helper, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Task.MarkComplete(ctx, helper, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Task.ConfirmComplete(ctx, requester, task.ID); err != nil {
		t.Fatal(err)
	}

	created, err := svc.Review.Submit(ctx, requester, task.ID, model.ReviewInput{
		Score: 5, Tags: []string{"kind", "reliable"}, Comment: "很靠谱",
	})
	if err != nil {
		t.Fatal(err)
	}
	created.Tags[0] = "late"

	views, err := svc.Review.ListByTask(ctx, requester, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 {
		t.Fatalf("want one stored review, got %d", len(views))
	}
	if got := views[0].Tags[0]; got != "kind" {
		t.Fatalf("mutating the returned review contaminated stored state: stored_tag=%q want=%q", got, "kind")
	}
}
