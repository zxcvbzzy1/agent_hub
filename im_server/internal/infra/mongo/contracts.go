package mongo

import "agenthub/internal/infra/interfaces"

// 编译时检查：各个仓储实现了 infra 的统一接口。
var (
	_ interfaces.UserRepository         = (*Users)(nil)
	_ interfaces.SessionRepository      = (*Sessions)(nil)
	_ interfaces.ConversationRepository = (*Conversations)(nil)
	_ interfaces.MessageRepository      = (*Messages)(nil)
	_ interfaces.FavoriteRepository     = (*Favorites)(nil)
	_ interfaces.RunRepository          = (*Runs)(nil)
	_ interfaces.FileRepository         = (*Files)(nil)
	_ interfaces.LinkRepository         = (*FileLinks)(nil)
	_ interfaces.ArtifactRepository     = (*Artifacts)(nil)
	_ interfaces.EventRepository        = (*Events)(nil)
)
