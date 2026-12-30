package agentflow

import (
	"context"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/legacy/domain/skill"
)

func toSkill(item *pb.Skill) skill.Skill {
	return skill.Skill{ID: item.GetSkillId(), Name: item.GetName(), Description: item.GetDescription(),
		Content: item.GetContent(), Tags: list(item.GetTags()), OwnerID: item.GetOwnerId(), Builtin: item.GetBuiltin()}
}

func skillContent(item skill.Skill) *pb.SkillContent {
	return &pb.SkillContent{Name: item.Name, Description: item.Description, Content: item.Content, Tags: item.Tags}
}

type skillHolder interface{ GetSkill() *pb.Skill }

func skillOf(response skillHolder, err error) (skill.Skill, error) {
	if err != nil {
		return skill.Skill{}, err
	}
	return toSkill(response.GetSkill()), nil
}

// ListSkills 返回全部技能。
func (c *Client) ListSkills(ctx context.Context) ([]skill.Skill, error) {
	response, err := c.skills.ListSkills(ctx, &pb.ListSkillsRequest{})
	if err != nil {
		return nil, err
	}
	items := make([]skill.Skill, 0, len(response.GetSkills()))
	for _, item := range response.GetSkills() {
		items = append(items, toSkill(item))
	}
	return items, nil
}

// GetSkill 返回一个技能。
func (c *Client) GetSkill(ctx context.Context, id string) (skill.Skill, error) {
	return skillOf(c.skills.GetSkill(ctx, &pb.GetSkillRequest{SkillId: id}))
}

// CreateSkill 新建技能。
func (c *Client) CreateSkill(ctx context.Context, userID string, item skill.Skill) (skill.Skill, error) {
	return skillOf(c.skills.CreateSkill(ctx, &pb.CreateSkillRequest{UserId: userID, SkillId: item.ID, Content: skillContent(item)}))
}

// UpdateSkill 修改自己创建的技能。
func (c *Client) UpdateSkill(ctx context.Context, userID string, item skill.Skill) (skill.Skill, error) {
	return skillOf(c.skills.UpdateSkill(ctx, &pb.UpdateSkillRequest{UserId: userID, SkillId: item.ID, Content: skillContent(item)}))
}

// CopySkill 复制技能，复制后的技能属于当前用户。
func (c *Client) CopySkill(ctx context.Context, userID, id string) (skill.Skill, error) {
	return skillOf(c.skills.CopySkill(ctx, &pb.CopySkillRequest{UserId: userID, SkillId: id}))
}

// DeleteSkill 删除自己创建的技能。
func (c *Client) DeleteSkill(ctx context.Context, userID, id string) error {
	_, err := c.skills.DeleteSkill(ctx, &pb.DeleteSkillRequest{UserId: userID, SkillId: id})
	return err
}
