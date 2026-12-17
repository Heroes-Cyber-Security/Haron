package types

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTimeTravelDefaultsAndAllowedOptions(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want TimeTravelConfig
	}{
		{"omitted", "", TimeTravelConfig{[]string{}, []string{"1x"}, []string{}}},
		{"old key", "timemachine: {rewinds: [5m], fastforward: [2x], skips: [1d]}", TimeTravelConfig{[]string{}, []string{"1x"}, []string{}}},
		{"empty", "time_travel: {rewinds: [], fastforward: [], skips: []}", TimeTravelConfig{[]string{}, []string{"1x"}, []string{}}},
		{"normal speed only", "time_travel: {fastforward: [1x]}", TimeTravelConfig{[]string{}, []string{"1x"}, []string{}}},
		{
			"author options",
			"time_travel: {rewinds: [5m, 10m, 30m], fastforward: [2x, 4x], skips: [5m, 10m, 30m]}",
			TimeTravelConfig{[]string{"5m", "10m", "30m"}, []string{"1x", "2x", "4x"}, []string{"5m", "10m", "30m"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var config ChallengeConfig
			if err := yaml.Unmarshal([]byte(test.yaml), &config); err != nil {
				t.Fatal(err)
			}
			if got := config.TimeTravel.normalized(); !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}

	authored := tests[len(tests)-1].want
	if got, blocks := authored.ActionValue("rewind", "10m"); got != 600 || blocks {
		t.Errorf("rewind duration = %d, want 600", got)
	}
	if got, _ := authored.ActionValue("skip", "20m"); got != 0 {
		t.Errorf("unauthorized skip duration = %d, want 0", got)
	}
	if got, blocks := authored.ActionValue("fastforward", "1x"); got != 1 || blocks {
		t.Errorf("normal speed = %d, want 1", got)
	}
}

func TestTimeTravelDayDurations(t *testing.T) {
	var config ChallengeConfig
	data := []byte("time_travel: {rewinds: [1d2h, 0d, 1d-1h], skips: [1d]}")
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	options := config.TimeTravel.normalized()
	if want := []string{"1d"}; !reflect.DeepEqual(options.Skips, want) {
		t.Errorf("skip options = %v, want %v", options.Skips, want)
	}
	if got, blocks := options.ActionValue("skip", "1d"); got != 86400 || blocks {
		t.Errorf("skip duration = %d, want 86400", got)
	}
	if want := []string{"1d2h"}; !reflect.DeepEqual(options.Rewinds, want) {
		t.Errorf("rewind options = %v, want %v", options.Rewinds, want)
	}
	if seconds, blocks := options.RewindHistory(); seconds != 93600 || blocks != 0 {
		t.Errorf("rewind history = (%d, %d), want (93600, 0)", seconds, blocks)
	}
}

func TestTimeTravelBlockOptions(t *testing.T) {
	var config ChallengeConfig
	data := []byte("time_travel: {rewinds: [5m, 2blocks], skips: [1block, 2block, 2b, 0b, 100001b, 18446744073709551616b]}")
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	options := config.TimeTravel.normalized()
	want := []string{"1block", "2block", "2b"}
	if !reflect.DeepEqual(options.Skips, want) {
		t.Fatalf("skip options = %v, want %v", options.Skips, want)
	}
	for i, value := range want {
		if count, blocks := options.ActionValue("skip", value); count != uint64(min(i+1, 2)) || !blocks {
			t.Errorf("skip %s = (%d, %t)", value, count, blocks)
		}
	}
	if count, blocks := options.ActionValue("rewind", "2blocks"); count != 2 || !blocks {
		t.Errorf("rewind 2blocks = (%d, %t), want (2, true)", count, blocks)
	}
	if count, _ := options.ActionValue("skip", "3b"); count != 0 {
		t.Errorf("unauthorized skip = %d, want 0", count)
	}
	if seconds, blocks := options.RewindHistory(); seconds != 300 || blocks != 2 {
		t.Errorf("rewind history = (%d, %d), want (300, 2)", seconds, blocks)
	}
}
