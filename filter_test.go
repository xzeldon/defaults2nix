package main

import "testing"

func TestFilterUUIDsKeepsEmptyStrings(t *testing.T) {
	in := dict{{"empty", str("")}, {"id", str("A8604994-4D31-471E-B7F1-D60AC97A287C")}}
	want := "{\n  empty = \"\";\n}"
	if got := (Filter{UUIDs: true}).apply(in).nix(0); got != want {
		t.Errorf("apply() = %q, want %q", got, want)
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
			"dates: keys",
			Filter{Dates: true},
			dict{
				{"UpdateDate", str("x")},
				{"checkedAt", num("1")},
				{"savedAt", num("2")},
				{"StartTime", num("3")},
				{"connected@Display:2", num("4")},
				{"Category", str("y")},
			},
			"{\n  Category = \"y\";\n}",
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
				{"normal", num("3")},
			},
			"{\n  normal = 3;\n}",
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
