// Package clock 定义对外使用的时间格式。
package clock

import "time"

// Seconds 是 Unix 时间，单位为秒，小数部分精确到微秒。0 表示没有发生。
type Seconds float64

// From 转换标准库时间。
func From(t time.Time) Seconds {
	if t.IsZero() {
		return 0
	}
	return Seconds(float64(t.UnixMicro()) / 1e6)
}

// Time 转换成标准库时间。
func (s Seconds) Time() time.Time {
	if s == 0 {
		return time.Time{}
	}
	return time.UnixMicro(int64(float64(s) * 1e6))
}

// Add 返回一段时间之后的时刻。
func (s Seconds) Add(d time.Duration) Seconds { return s + Seconds(d.Seconds()) }
