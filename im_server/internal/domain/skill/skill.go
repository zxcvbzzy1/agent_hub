// Package skill 定义技能。技能对所有人可见，只有创建者可以修改。
package skill

// Skill 是一个技能。
type Skill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Content     string   `json:"content"`
	Tags        []string `json:"tags"`
	OwnerID     string   `json:"owner_id"`
	Builtin     bool     `json:"builtin"`
}
