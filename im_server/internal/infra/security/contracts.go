package security

import "agenthub/internal/infra/interfaces"

// 编译时检查：实现了 infra 的统一接口。
var (
	_ interfaces.PasswordHasher = Argon2id{}
	_ interfaces.TokenIssuer    = Tokens{}
	_ interfaces.IDGenerator    = UUIDs{}
)
