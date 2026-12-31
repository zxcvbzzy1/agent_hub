package flow

import (
	"context"

	"agenthub/internal/domain"
	"agenthub/internal/domain/asset"
)

// DeleteFile 删除自己的附件，并通知用到它的会话。
func (f *Flows) DeleteFile(ctx context.Context, userID, id string) (view asset.FileView, err error) {
	c := domain.NewCtx(ctx, userID, domain.Request{})
	err = f.act(c, "删除附件", func(c *domain.Ctx) error {
		file, err := f.Files.Delete(c, id)
		if err == nil {
			view = file.View()
		}
		return err
	})
	return view, err
}

// SweepFiles 清理过期的暂存附件和没有删除干净的附件，由后台定时执行。
func (f *Flows) SweepFiles(ctx context.Context) error {
	c := domain.NewCtx(ctx, "", domain.Request{})
	var stale []asset.Sweeping
	return run(c,
		step("查找附件", func(c *domain.Ctx) (err error) {
			stale, err = f.Files.FindStale(c)
			return err
		}),
		step("检查消息", f.Messages.FindSaved),
		step("清理附件", func(c *domain.Ctx) error { f.Files.Sweep(c, stale); return nil }),
		step("发布事件", f.Events.Publish),
	)
}
