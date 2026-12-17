package types

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const DefaultFastForward = "1x"

type TimeMachineConfig struct {
	Rewinds     []string `yaml:"rewinds" json:"rewinds"`
	FastForward []string `yaml:"fastforward" json:"fastforward"`
	Skips       []string `yaml:"skips" json:"skips"`
}

func durationSeconds(value string) uint64 {
	duration, err := time.ParseDuration(value)
	if err != nil || duration < time.Second || duration%time.Second != 0 {
		return 0
	}
	return uint64(duration / time.Second)
}

func speedMultiplier(value string) uint64 {
	number, ok := strings.CutSuffix(value, "x")
	if !ok {
		return 0
	}
	speed, err := strconv.ParseUint(number, 10, 32)
	if err != nil || strconv.FormatUint(speed, 10) != number {
		return 0
	}
	return speed
}

func (c TimeMachineConfig) normalized() TimeMachineConfig {
	return TimeMachineConfig{
		Rewinds:     validOptions([]string{}, c.Rewinds, durationSeconds),
		FastForward: validOptions([]string{DefaultFastForward}, c.FastForward, speedMultiplier),
		Skips:       validOptions([]string{}, c.Skips, durationSeconds),
	}
}

func validOptions(options, authored []string, parse func(string) uint64) []string {
	for _, value := range authored {
		if parse(value) > 0 && !slices.Contains(options, value) {
			options = append(options, value)
		}
	}
	return options
}

func (c TimeMachineConfig) LongestRewind() uint64 {
	var longest uint64
	for _, value := range c.Rewinds {
		longest = max(longest, durationSeconds(value))
	}
	return longest
}

func (c TimeMachineConfig) ActionValue(action, value string) uint64 {
	switch action {
	case "rewind":
		if slices.Contains(c.Rewinds, value) {
			return durationSeconds(value)
		}
	case "fastforward":
		if slices.Contains(c.FastForward, value) {
			return speedMultiplier(value)
		}
	case "skip":
		if slices.Contains(c.Skips, value) {
			return durationSeconds(value)
		}
	}
	return 0
}
