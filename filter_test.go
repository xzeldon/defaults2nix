package main

import "testing"

func TestFilterUUIDsKeepsEmptyStrings(t *testing.T) {
	in := dict{{"empty", str("")}, {"id", str("A8604994-4D31-471E-B7F1-D60AC97A287C")}}
	want := "{\n  empty = \"\";\n}"
	if got := (Filter{UUIDs: true}).applyDict(in).nix(0); got != want {
		t.Errorf("applyDict() = %q, want %q", got, want)
	}
}

func TestFilter(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		in     dict
		want   string
	}{
		{
			"no filter keeps everything",
			Filter{},
			dict{
				{"UpdateDate", str("2026-11-06 14:42:34 +0000")},
				{"NSWindow Frame Dock", str("1 2 3 4 5 6 7 8")},
				{"UUID", str("A8604994-4D31-471E-B7F1-D60AC97A287C")},
				{"Stamp", date("2026-11-06T14:42:34Z")},
			},
			"{\n  UpdateDate = \"2026-11-06 14:42:34 +0000\";\n  \"NSWindow Frame Dock\" = \"1 2 3 4 5 6 7 8\";\n  UUID = \"A8604994-4D31-471E-B7F1-D60AC97A287C\";\n  Stamp = \"2026-11-06T14:42:34Z\";\n}",
		},
		{
			"dates: date values under any key",
			Filter{Dates: true},
			dict{{"Stamp", date("2026-11-06T14:42:34Z")}, {"Category", str("y")}},
			"{\n  Category = \"y\";\n}",
		},
		{
			"dates: date values inside arrays",
			Filter{Dates: true},
			dict{{"a", array{date("2026-11-06T14:42:34Z"), str("kept")}}},
			"{\n  a = [\n    \"kept\"\n  ];\n}",
		},
		{
			"dates: string value formats",
			Filter{Dates: true},
			dict{
				{"a", str("2026-11-06 14:42:34 +0000")},
				{"b", str("2026-11-06T14:42:34Z")},
				{"c", str("2026-11-06")},
				{"d", str("not a date")},
				{"e", str("2026-08-20T15")},
				{"f", str("Sat, 21 Feb 2026 21:31:29 GMT")},
				{"g", str("11/29/2026, 18:17:04.0710")},
			},
			"{\n  d = \"not a date\";\n}",
		},
		{
			"dates: year outside 1900-2100 is kept",
			Filter{Dates: true},
			dict{{"a", str("1800-01-01")}, {"b", str("2200-01-01")}},
			"{\n  a = \"1800-01-01\";\n  b = \"2200-01-01\";\n}",
		},
		{
			"dates: numbers under time keys",
			Filter{Dates: true},
			dict{
				{"UpdateDate", num("793949876")},
				{"checkedAt", num("1793686561")},
				{"savedAt", num("807357906.7")},
				{"StartTime", num("-793949876")},
				{"connected@Display:2", num("1771709476900")},
				{"LastUpdateCheckTime", num("793949876.5")},
				{"support_ts", num("1793686561")},
				{"lastUpdated", num("1793686561")},
				{"SKTransactionUpdatesLastChecked", num("807357906.7")},
				{"timerEndInterval", num("796088970.5")},
				{"starttimestamp", num("1771709476900")},
				{"latime", num("793747215.4")},
				{"Category", num("5")},
			},
			"{\n  Category = 5;\n}",
		},
		{
			"dates: numbers below a time key",
			Filter{Dates: true},
			dict{
				{"osInstalledDates", dict{{"26.6", num("807494024.4")}, {"build", str("25G83")}}},
				{"recentOpenedTimestamps", array{num("807494024.4"), dict{{"n", num("807494024.4")}}}},
				{"counts", dict{{"n", num("2")}}},
			},
			"{\n  osInstalledDates = {\n    build = \"25G83\";\n  };\n  recentOpenedTimestamps = [\n    {}\n  ];\n  counts = {\n    n = 2;\n  };\n}",
		},
		{
			"dates: text under time keys",
			Filter{Dates: true},
			dict{
				{"LastDateProviderSessionToken", str("1793949876")},
				{"LastDateTriggerIsScheduled", str("4001-01-01T00:00:00Z")},
				{"UpdateDate", str("x")},
				{"PollTime", str("60")},
			},
			"{\n  UpdateDate = \"x\";\n  PollTime = \"60\";\n}",
		},
		{
			"dates: settings whose key holds a time word",
			Filter{Dates: true},
			dict{
				{"update-interval", str("Once per week")},
				{"SUAutomaticallyUpdate", boolean(false)},
				{"updateChannel", str("release")},
				{"timerEnabled", boolean(false)},
				{"ScreenTimeSyncDisabled", boolean(true)},
				{"Database.BusyTimeout", num("30")},
				{"ShowDate", num("0")},
				{"PollTime", num("-1")},
				{"first minute of day time range", num("0")},
				{"last minute of day time range", num("1440")},
				{"dwellTimeDefaultAction", num("3.0")},
				{"lastKnownTimes", dict{{"world", num("99999999")}}},
			},
			"{\n  \"update-interval\" = \"Once per week\";\n  SUAutomaticallyUpdate = false;\n  updateChannel = \"release\";\n  timerEnabled = false;\n  ScreenTimeSyncDisabled = true;\n  \"Database.BusyTimeout\" = 30;\n  ShowDate = 0;\n  PollTime = -1;\n  \"first minute of day time range\" = 0;\n  \"last minute of day time range\" = 1440;\n  dwellTimeDefaultAction = 3.0;\n  lastKnownTimes = {\n    world = 99999999;\n  };\n}",
		},
		{
			"dates: inside arrays",
			Filter{Dates: true},
			dict{{"a", array{str("2026-11-06T14:42:34Z"), str("kept")}}},
			"{\n  a = [\n    \"kept\"\n  ];\n}",
		},
		{
			"state: keys and values",
			Filter{State: true},
			dict{
				{"NSWindow Frame Dock", str("x")},
				{"Main window Frame", str("x")},
				{"image window frame", str("y")},
				{"NSToolbar Configuration Browser", num("1")},
				{"appCache", num("2")},
				{"NSTableView Supports v2 Mailbox Usage", boolean(true)},
				{"normal", num("3")},
				{"WebKitPreferences.usesPageCache", boolean(true)},
			},
			"{\n  normal = 3;\n  \"WebKitPreferences.usesPageCache\" = true;\n}",
		},
		{
			"state: rect values",
			Filter{State: true},
			dict{
				{"a", str("{{0, 0}, {100, 100}}")},
				{"b", str("{40, 40}")},
				{"c", str("0 0 1920 1080 0 0 1920 1080 ")},
				{"d", str("keep me")},
			},
			"{\n  d = \"keep me\";\n}",
		},
		{
			"uuids: values and keys",
			Filter{UUIDs: true},
			dict{
				{"id", str("A8604994-4D31-471E-B7F1-D60AC97A287C")},
				{"hashed", str("_19a3bc4999bddb89e1a44f4b87bdc37c")},
				{"3906CAB3-0BD4-41A9-8C1E-80F806043E7D", num("1")},
				{"not-a-uuid", str("A8604994-4D31-471E-B7F1")},
			},
			"{\n  \"not-a-uuid\" = \"A8604994-4D31-471E-B7F1\";\n}",
		},
		{
			"all filters together",
			Filter{Dates: true, State: true, UUIDs: true},
			dict{
				{"a", str("2026-11-06")},
				{"b", str("{{0, 0}, {1, 1}}")},
				{"c", str("A8604994-4D31-471E-B7F1-D60AC97A287C")},
				{"d", boolean(true)},
			},
			"{\n  d = true;\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.applyDict(tt.in).nix(0); got != tt.want {
				t.Errorf("applyDict() = %q, want %q", got, tt.want)
			}
		})
	}
}
