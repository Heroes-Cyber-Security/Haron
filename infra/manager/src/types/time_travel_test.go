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
	if got := authored.ActionValue("rewind", "10m"); got != 600 {
		t.Errorf("rewind duration = %d, want 600", got)
	}
	if got := authored.ActionValue("skip", "20m"); got != 0 {
		t.Errorf("unauthorized skip duration = %d, want 0", got)
	}
	if got := authored.ActionValue("fastforward", "1x"); got != 1 {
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
	if got := options.ActionValue("skip", "1d"); got != 86400 {
		t.Errorf("skip duration = %d, want 86400", got)
	}
	if want := []string{"1d2h"}; !reflect.DeepEqual(options.Rewinds, want) {
		t.Errorf("rewind options = %v, want %v", options.Rewinds, want)
	}
	if got := options.LongestRewind(); got != 93600 {
		t.Errorf("longest rewind = %d, want 93600", got)
	}
}
