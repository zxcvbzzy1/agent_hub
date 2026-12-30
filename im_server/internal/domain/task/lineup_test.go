package task

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/domain"
)

var visible = []domain.VisibleAgent{
	{ID: DefaultLeadID, Type: TypeExecutor}, {ID: DefaultPlannerID, Type: TypePlanner},
	{ID: AssistantID, Type: TypeExecutor}, {ID: "a", Type: TypeExecutor}, {ID: "b", Type: TypeExecutor}, {ID: "p", Type: TypePlanner},
}

// leadByPlanner 与插件里的计划模式一致。
type leadByPlanner struct{}

func (leadByPlanner) Name() string { return "plan" }

func (leadByPlanner) Lead(id, agentType string) (string, bool) {
	if agentType == TypePlanner {
		return id, false
	}
	return DefaultPlannerID, true
}

func TestSelectLineup(t *testing.T) {
	react, plan := reactMode{}, leadByPlanner{}
	none := []string{}
	cases := []struct {
		name              string
		mode              Mode
		lead              string
		members, mentions []string
		want              Lineup
	}{
		{"没有设置时用默认主智能体，可以请全部执行者", react, "", nil, nil,
			Lineup{DefaultLeadID, []string{"a", "b"}, none}},
		{"主智能体已删除时用默认的", react, "gone", nil, nil, Lineup{DefaultLeadID, []string{"a", "b"}, none}},
		{"成员限制可以请的范围", react, "a", []string{"b"}, nil, Lineup{"a", []string{"b"}, none}},
		{"点名一个时由它回答", react, "a", []string{"a"}, []string{"b"}, Lineup{"b", []string{"a"}, none}},
		{"点名多个时主智能体不变", react, DefaultLeadID, []string{"a"}, []string{"a", "b"},
			Lineup{DefaultLeadID, []string{"a", "b"}, []string{"a", "b"}}},
		{"点名里包含主智能体", react, "a", nil, []string{"a", "b"},
			Lineup{"a", []string{"b", DefaultLeadID}, []string{"b"}}},
		{"计划模式由规划者带队", plan, "a", []string{"b"}, nil, Lineup{DefaultPlannerID, []string{"a", "b"}, none}},
		{"计划模式可以用自己的规划者", plan, "p", []string{"b"}, nil, Lineup{"p", []string{"b"}, none}},
		{"内置助手带队时可以请全部执行者", react, AssistantID, nil, nil,
			Lineup{AssistantID, []string{DefaultLeadID, "a", "b"}, none}},
		{"加入成员后内置助手可以参与", react, "a", []string{AssistantID}, nil, Lineup{"a", []string{AssistantID}, none}},
		{"普通模式不能由规划者带队", react, "p", []string{"b"}, nil, Lineup{DefaultLeadID, []string{"b"}, none}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, selectLineup(c.mode, c.lead, c.members, c.mentions, visible))
		})
	}
}
