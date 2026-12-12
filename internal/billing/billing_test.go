package billing

import (
	"testing"
	"time"
)

func TestDerive(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	day := 24 * time.Hour
	grace := 7 * day
	cases := []struct {
		name      string
		paidUntil *time.Time
		plan      string
		paused    bool
		demo      bool
		want      Status
		daysLeft  int
	}{
		{"fresh trial", at(30 * day), "trial", false, false, Trial, 30},
		{"trial with hours left rounds up", at(5 * time.Hour), "trial", false, false, Trial, 1},
		{"paid", at(10 * day), "paid", false, false, Active, 10},
		{"due just now", at(-time.Minute), "trial", false, false, Due, 7},
		{"due after paying once", at(-3 * day), "paid", false, false, Due, 4},
		{"last minute of grace", at(-grace + time.Minute), "paid", false, false, Due, 1},
		{"past grace", at(-grace - time.Minute), "trial", false, false, Suspended, 0},
		{"admin paused while paid", at(20 * day), "paid", true, false, Suspended, 0},
		{"admin paused while due", at(-day), "trial", true, false, Suspended, 0},
		{"no paid_until yet", nil, "trial", false, false, Trial, 0},
		{"demo past grace", at(-30 * day), "trial", false, true, Active, 0},
		{"demo admin paused", at(-30 * day), "trial", true, true, Active, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Derive(now, c.paidUntil, c.plan, c.paused, c.demo, grace)
			if got.Status != c.want || got.DaysLeft != c.daysLeft {
				t.Fatalf("got %s with %d days left, want %s with %d", got.Status, got.DaysLeft, c.want, c.daysLeft)
			}
			if c.demo && (got.Plan != "paid" || got.AdminPaused || got.PaidUntil != nil) {
				t.Fatalf("demo shop billing %+v, want a plain paid plan", got)
			}
		})
	}
}

func TestDeriveLeftIsExact(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	paidUntil := now.Add(90 * time.Second)
	if got := Derive(now, &paidUntil, "trial", false, false, time.Minute); got.Left != 90*time.Second || got.DaysLeft != 1 {
		t.Fatalf("trial: %+v, want 90s left", got)
	}
	paidUntil = now.Add(-20 * time.Second)
	if got := Derive(now, &paidUntil, "trial", false, false, time.Minute); got.Left != 40*time.Second {
		t.Fatalf("due: %+v, want 40s to suspension", got)
	}
	if got := Derive(now, &paidUntil, "trial", true, false, time.Minute); got.Left != 0 || got.DaysLeft != 0 {
		t.Fatalf("admin paused: %+v, want nothing left", got)
	}
}

func TestDeriveMinutePeriods(t *testing.T) {
	start := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	paidUntil := start.Add(2 * time.Minute)
	for _, c := range []struct {
		after time.Duration
		want  Status
	}{
		{0, Trial},
		{119 * time.Second, Trial},
		{121 * time.Second, Due},
		{239 * time.Second, Due},
		{241 * time.Second, Suspended},
	} {
		if got := Derive(start.Add(c.after), &paidUntil, "trial", false, false, 2*time.Minute); got.Status != c.want {
			t.Fatalf("after %s: got %s, want %s", c.after, got.Status, c.want)
		}
	}
}

func TestParsePeriod(t *testing.T) {
	def := 30 * 24 * time.Hour
	for _, c := range []struct {
		in   string
		want time.Duration
	}{
		{"30d", 30 * 24 * time.Hour},
		{"7d", 7 * 24 * time.Hour},
		{"1.5d", 36 * time.Hour},
		{" 10m ", 10 * time.Minute},
		{"2m", 2 * time.Minute},
		{"90s", 90 * time.Second},
		{"1h30m", 90 * time.Minute},
		{"", def},
		{"thirty", def},
		{"30", def},
		{"d", def},
		{"-3d", def},
		{"0d", def},
		{"-5m", def},
		{"0s", def},
		{"30days", def},
		{"99999999d", def},
	} {
		if got := ParsePeriod(c.in, def); got != c.want {
			t.Errorf("ParsePeriod(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestPeriodsUnderASecondFallBack(t *testing.T) {
	def := 7 * 24 * time.Hour
	for _, in := range []string{"1e-300d", "1e-15d", "0x1p-80d", "0.00001d", "1ns", "999ms", "NaNd", "Infd"} {
		if got := ParsePeriod(in, def); got != def {
			t.Errorf("ParsePeriod(%q) = %s, want the default %s", in, got, def)
		}
	}
	for in, want := range map[string]time.Duration{"1s": time.Second, "0.0001d": 8640 * time.Millisecond} {
		if got := ParsePeriod(in, def); got != want {
			t.Errorf("ParsePeriod(%q) = %s, want %s", in, got, want)
		}
	}
}
