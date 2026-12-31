package schedule

import (
	"testing"
	"time"

	"cleanall/internal/rules"
	"cleanall/internal/store"
)

func TestNext(t *testing.T) {
	now := time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local) // thứ Năm
	for _, x := range []struct {
		c    rules.Cadence
		p    store.Plan
		want string
	}{
		{rules.Daily, store.Plan{Time: "12:30"}, "2027-01-01 12:30"},
		{rules.Daily, store.Plan{Time: "19:00"}, "2026-12-31 19:00"},
		{rules.Weekly, store.Plan{Time: "12:30", Weekday: 4}, "2027-01-07 12:30"},
		{rules.Weekly, store.Plan{Time: "12:30", Weekday: 0}, "2027-01-03 12:30"},
		{rules.Monthly, store.Plan{Time: "12:30", Day: 28}, "2027-01-28 12:30"},
	} {
		if got := Next(x.c, x.p, now).Format("2006-01-02 15:04"); got != x.want {
			t.Errorf("%s %+v: %s, muốn %s", x.c, x.p, got, x.want)
		}
	}
}

func TestPrev(t *testing.T) {
	now := time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local)
	for c, want := range map[rules.Cadence]string{rules.Daily: "2026-12-31 12:30", rules.Weekly: "2026-12-28 12:30", rules.Monthly: "2026-12-05 12:30"} {
		if got := Prev(c, store.Plan{Time: "12:30", Weekday: 1, Day: 5}, now).Format("2006-01-02 15:04"); got != want {
			t.Errorf("%s: %s, muốn %s", c, got, want)
		}
	}
}
