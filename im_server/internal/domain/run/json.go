package run

import "encoding/json"

// MarshalJSON 保证列表为空时输出 []，而不是 null。
func (r Run) MarshalJSON() ([]byte, error) {
	type plain Run
	r.AvailableAgents = present(r.AvailableAgents)
	r.RequiredAgents = present(r.RequiredAgents)
	r.Agents = present(r.Agents)
	return json.Marshal(plain(r))
}

// MarshalJSON 保证没有待处理的确认时输出 []，而不是 null。
func (c Card) MarshalJSON() ([]byte, error) {
	type plain Card
	c.Confirmations = present(c.Confirmations)
	return json.Marshal(plain(c))
}

func present[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
