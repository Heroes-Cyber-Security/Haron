package types

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const DefaultFastForward = "1x"
const maxSkipBlocks = 100_000

type TimeTravelConfig struct {
	Rewinds     []string `yaml:"rewinds" json:"rewinds"`
	FastForward []string `yaml:"fastforward" json:"fastforward"`
	Skips       []string `yaml:"skips" json:"skips"`
}

func durationSeconds(value string) uint64 {
	if days, remainder, ok := strings.Cut(value, "d"); ok {
		count, err := strconv.ParseUint(days, 10, 32)
		if err != nil {
			return 0
		}
		// Convert whole days to hours so ParseDuration handles the remaining units
		// and rejects values that would overflow time.Duration.
		value = strconv.FormatUint(count*24, 10) + "h" + remainder
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration < time.Second || duration%time.Second != 0 {
		return 0
	}
	return uint64(duration / time.Second)
}

func blockCount(value string) uint64 {
	for _, unit := range []string{"blocks", "block", "b"} {
		if number, ok := strings.CutSuffix(value, unit); ok {
			count, err := strconv.ParseUint(number, 10, 64)
			if err == nil {
				return count
			}
			return 0
		}
	}
	return 0
}

func timeTravelAmount(value string) (amount uint64, blocks bool) {
	if count := blockCount(value); count > 0 {
		return count, true
	}
	return durationSeconds(value), false
}

func validTimeTravelAmount(value string) uint64 {
	amount, _ := timeTravelAmount(value)
	return amount
}

func validSkipAmount(value string) uint64 {
	amount, blocks := timeTravelAmount(value)
	if blocks && amount > maxSkipBlocks {
		return 0
	}
	return amount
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

func (c TimeTravelConfig) normalized() TimeTravelConfig {
	return TimeTravelConfig{
		Rewinds:     validOptions([]string{}, c.Rewinds, validTimeTravelAmount),
		FastForward: validOptions([]string{DefaultFastForward}, c.FastForward, speedMultiplier),
		Skips:       validOptions([]string{}, c.Skips, validSkipAmount),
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

func (c TimeTravelConfig) RewindHistory() (seconds, blocks uint64) {
	for _, value := range c.Rewinds {
		seconds = max(seconds, durationSeconds(value))
		blocks = max(blocks, blockCount(value))
	}
	return seconds, blocks
}

func (c TimeTravelConfig) ActionValue(action, value string) (amount uint64, blocks bool) {
	switch action {
	case "rewind":
		if slices.Contains(c.Rewinds, value) {
			return timeTravelAmount(value)
		}
	case "fastforward":
		if slices.Contains(c.FastForward, value) {
			return speedMultiplier(value), false
		}
	case "skip":
		if slices.Contains(c.Skips, value) && validSkipAmount(value) > 0 {
			return timeTravelAmount(value)
		}
	}
	return 0, false
}
