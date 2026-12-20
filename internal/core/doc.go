// Package core is the picker without its terminal UI: a state machine that
// takes events (State.Apply) and returns the I/O they need (Effects), and
// describes what to show as a Frame of plain data. It imports no Bubble Tea,
// Lip Gloss or terminal package; the root package adapts it to them.
//
// Untrusted text (file names, file contents, errors) reaches a Frame only as
// SafeText, which only Sanitize creates. A custom PreviewFunc's output is the
// one deliberate exception and travels as RawANSI.
package core
