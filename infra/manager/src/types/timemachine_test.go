package types

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestTimeMachineDefaultsAndAllowedOptions(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want TimeMachineConfig
	}{
		{"omitted", "", TimeMachineConfig{[]string{}, []string{"1x"}, []string{}}},
		{"empty", "timemachine: {rewinds: [], fastforward: [], skips: []}", TimeMachineConfig{[]string{}, []string{"1x"}, []string{}}},
		{"normal speed only", "timemachine: {fastforward: [1x]}", TimeMachineConfig{[]string{}, []string{"1x"}, []string{}}},
		{
			"author options",
			"timemachine: {rewinds: [5m, 10m, 30m], fastforward: [2x, 4x], skips: [5m, 10m, 30m]}",
			TimeMachineConfig{[]string{"5m", "10m", "30m"}, []string{"1x", "2x", "4x"}, []string{"5m", "10m", "30m"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var config ChallengeConfig
			if err := yaml.Unmarshal([]byte(test.yaml), &config); err != nil {
				t.Fatal(err)
			}
			if got := config.TimeMachine.normalized(); !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}

	authored := tests[3].want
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
