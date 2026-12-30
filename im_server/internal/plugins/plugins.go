// Package plugins 是内置插件，每个文件一个。新增能力时新增文件，并加到 Builtin 里。
//
// 插件通过业务声明的扩展点提供能力，可以在配置里单独关闭。
package plugins

import (
	"agenthub/internal/domain/asset"
	"agenthub/internal/domain/chat"
	"agenthub/internal/kernel"
)

// Deps 是插件要用到的业务服务。
type Deps struct {
	Messages  *chat.MessageService
	Favorites *chat.FavoriteService
	Files     *asset.FileService
}

// Builtin 返回全部内置插件。
func Builtin(deps Deps) []kernel.Plugin {
	return []kernel.Plugin{
		contentPlugin{},
		artifactPlugin{},
		modePlugin{},
		questionPlugin{messages: deps.Messages, files: deps.Files},
		creationPlugin{messages: deps.Messages},
		favoritePlugin{favorites: deps.Favorites},
	}
}
