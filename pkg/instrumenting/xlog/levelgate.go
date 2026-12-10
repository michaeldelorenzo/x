package xlog

import "go.uber.org/zap/zapcore"

// levelGateCore wraps a zapcore.Core so that it never receives entries below
// a minimum level, regardless of the wrapped core's own threshold.
//
// zapcore.NewTee hands an entry to every core whose Enabled returns true, so
// without this gate an extra core configured at Info would still receive Info
// entries when xlog's Level is "error" or "silent". zapcore.NewIncreaseLevelCore
// is not used because it errors when the wrapped core's threshold is already
// higher than the requested level.
type levelGateCore struct {
	zapcore.Core
	min zapcore.Level
}

// newLevelGateCore returns core gated so that only entries at or above min
// reach it.
func newLevelGateCore(core zapcore.Core, min zapcore.Level) zapcore.Core {
	return &levelGateCore{Core: core, min: min}
}

// Enabled reports whether both the gate and the wrapped core accept level.
func (c *levelGateCore) Enabled(level zapcore.Level) bool {
	return level >= c.min && c.Core.Enabled(level)
}

// With returns a gated copy of the wrapped core with fields added.
func (c *levelGateCore) With(fields []zapcore.Field) zapcore.Core {
	return &levelGateCore{Core: c.Core.With(fields), min: c.min}
}

// Check lets the wrapped core register itself only when the gate allows the
// entry's level.
func (c *levelGateCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if ent.Level < c.min {
		return ce
	}
	return c.Core.Check(ent, ce)
}
