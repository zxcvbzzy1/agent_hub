package agentflow

import (
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

func seconds(value *timestamppb.Timestamp) clock.Seconds {
	if value == nil {
		return 0
	}
	return clock.From(value.AsTime())
}

// object 返回非 nil 的 map，界面拿到的总是一个对象。
func object(value *structpb.Struct) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value.AsMap()
}

func objects(values []*structpb.Struct) []map[string]any {
	items := make([]map[string]any, 0, len(values))
	for _, value := range values {
		items = append(items, object(value))
	}
	return items
}

// toStruct 转换请求里的对象，nil 表示没有设置。
func toStruct(value map[string]any) (*structpb.Struct, error) {
	if value == nil {
		return nil, nil
	}
	converted, err := structpb.NewStruct(value)
	if err != nil {
		return nil, fault.Wrap(fault.KindInvalid, "内容格式不正确", fmt.Errorf("convert struct: %w", err))
	}
	return converted, nil
}

func list(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

type resulter interface{ GetResult() *structpb.Struct }

// result 取出直接用于页面展示的内容。
func result(response resulter, err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	return object(response.GetResult()), nil
}
