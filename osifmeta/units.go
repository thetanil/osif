package osifmeta

import (
	"encoding/json"
	"fmt"
	"math"
)

// TimeValue is a duration tagged with its unit: {"seconds": s} or
// {"beats": [n, d]} (section 4, Units).
type TimeValue struct {
	Seconds *float64
	Beats   *[2]int64
}

// UnmarshalJSON decodes a time value. It rejects an object with more than one
// key, a negative or non-finite number of seconds, and beats that are not a
// non-negative integer fraction.
func (t *TimeValue) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("time value: %w", err)
	}
	if len(m) != 1 {
		return fmt.Errorf("time value must have exactly one key, got %d", len(m))
	}
	if raw, ok := m["seconds"]; ok {
		var s float64
		if err := json.Unmarshal(raw, &s); err != nil {
			return fmt.Errorf("seconds: %w", err)
		}
		if s < 0 || math.IsNaN(s) || math.IsInf(s, 0) {
			return fmt.Errorf("seconds must be a finite non-negative number")
		}
		t.Seconds = &s
		return nil
	}
	if raw, ok := m["beats"]; ok {
		f, err := parseFraction(raw)
		if err != nil {
			return err
		}
		t.Beats = &f
		return nil
	}
	return fmt.Errorf("time value must use seconds or beats")
}

// MarshalJSON encodes the value in the unit it was given in. The zero value
// is {"seconds": 0}.
func (t TimeValue) MarshalJSON() ([]byte, error) {
	if t.Beats != nil {
		return json.Marshal(map[string][2]int64{"beats": *t.Beats})
	}
	s := 0.0
	if t.Seconds != nil {
		s = *t.Seconds
	}
	return json.Marshal(map[string]float64{"seconds": s})
}

// SecondsAt converts the value to seconds at the given tempo. One beat is
// 60/bpm seconds.
func (t TimeValue) SecondsAt(bpm float64) float64 {
	if t.Beats != nil {
		return float64(t.Beats[0]) / float64(t.Beats[1]) * 60 / bpm
	}
	if t.Seconds != nil {
		return *t.Seconds
	}
	return 0
}

// RateValue is {"hz": n} or {"beats": [n, d]}, the length of one cycle.
type RateValue struct {
	Hz    *float64
	Beats *[2]int64
}

// UnmarshalJSON decodes a rate value. It rejects an object with more than one
// key, a negative or non-finite frequency, and a cycle length in beats that is
// not a positive integer fraction.
func (r *RateValue) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("rate value: %w", err)
	}
	if len(m) != 1 {
		return fmt.Errorf("rate value must have exactly one key, got %d", len(m))
	}
	if raw, ok := m["hz"]; ok {
		var h float64
		if err := json.Unmarshal(raw, &h); err != nil {
			return fmt.Errorf("hz: %w", err)
		}
		if h < 0 || math.IsNaN(h) || math.IsInf(h, 0) {
			return fmt.Errorf("hz must be a finite non-negative number")
		}
		r.Hz = &h
		return nil
	}
	if raw, ok := m["beats"]; ok {
		f, err := parseFraction(raw)
		if err != nil {
			return err
		}
		if f[0] <= 0 {
			return fmt.Errorf("rate in beats must be positive")
		}
		r.Beats = &f
		return nil
	}
	return fmt.Errorf("rate value must use hz or beats")
}

// MarshalJSON encodes the value in the unit it was given in. The zero value
// is {"hz": 0}.
func (r RateValue) MarshalJSON() ([]byte, error) {
	if r.Beats != nil {
		return json.Marshal(map[string][2]int64{"beats": *r.Beats})
	}
	h := 0.0
	if r.Hz != nil {
		h = *r.Hz
	}
	return json.Marshal(map[string]float64{"hz": h})
}

// HzAt converts the rate to cycles per second at the given tempo.
func (r RateValue) HzAt(bpm float64) float64 {
	if r.Beats != nil {
		cycleSec := float64(r.Beats[0]) / float64(r.Beats[1]) * 60 / bpm
		return 1 / cycleSec
	}
	if r.Hz != nil {
		return *r.Hz
	}
	return 0
}

// parseFraction decodes [numerator, denominator] as two integers, with the
// numerator not negative and the denominator positive.
func parseFraction(raw json.RawMessage) ([2]int64, error) {
	var nums []float64
	if err := json.Unmarshal(raw, &nums); err != nil || len(nums) != 2 {
		return [2]int64{}, fmt.Errorf("beats must be [numerator, denominator]")
	}
	for _, n := range nums {
		if n != math.Trunc(n) || math.Abs(n) > 1<<53 {
			return [2]int64{}, fmt.Errorf("beats numerator and denominator must be integers")
		}
	}
	if nums[1] <= 0 {
		return [2]int64{}, fmt.Errorf("beats denominator must be positive")
	}
	if nums[0] < 0 {
		return [2]int64{}, fmt.Errorf("beats must not be negative")
	}
	return [2]int64{int64(nums[0]), int64(nums[1])}, nil
}

// KeyHz12TET returns the frequency of a MIDI key plus cents in 12-tone equal
// temperament with key 69 at 440 Hz.
func KeyHz12TET(key int, cents float64) float64 {
	return 440 * math.Pow(2, (float64(key)-69)/12+cents/1200)
}
