package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/legacy/domain/run"
)

var visible = []Agent{
	{ID: DefaultLeadID, Type: TypeExecutor}, {ID: DefaultPlannerID, Type: TypePlanner},
	{ID: "a", Type: TypeExecutor}, {ID: "b", Type: TypeExecutor}, {ID: "p", Type: TypePlanner},
}

func TestSelectLineup(t *testing.T) {
	none := []string{}
	cases := []struct {
		name              string
		mode              run.Mode
		lead              string
		members, mentions []string
		want              Lineup
	}{
		{"没有设置时用默认主智能体，可以请全部执行者", run.ModeReact, "", nil, nil,
			Lineup{DefaultLeadID, []string{"a", "b"}, none}},
		{"主智能体已删除时用默认的", run.ModeReact, "gone", nil, nil, Lineup{DefaultLeadID, []string{"a", "b"}, none}},
		{"成员限制可以请的范围", run.ModeReact, "a", []string{"b"}, nil, Lineup{"a", []string{"b"}, none}},
		{"点名一个时由它回答", run.ModeReact, "a", []string{"a"}, []string{"b"}, Lineup{"b", []string{"a"}, none}},
		{"点名多个时主智能体不变", run.ModeReact, DefaultLeadID, []string{"a"}, []string{"a", "b"},
			Lineup{DefaultLeadID, []string{"a", "b"}, []string{"a", "b"}}},
		{"点名里包含主智能体", run.ModeReact, "a", nil, []string{"a", "b"},
			Lineup{"a", []string{"b", DefaultLeadID}, []string{"b"}}},
		{"计划模式由规划者带队", run.ModePlan, "a", []string{"b"}, nil, Lineup{DefaultPlannerID, []string{"a", "b"}, none}},
		{"计划模式可以用自己的规划者", run.ModePlan, "p", []string{"b"}, nil, Lineup{"p", []string{"b"}, none}},
		{"普通模式不能由规划者带队", run.ModeReact, "p", []string{"b"}, nil, Lineup{DefaultLeadID, []string{"b"}, none}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, SelectLineup(c.mode, c.lead, c.members, c.mentions, visible))
		})
	}
}
