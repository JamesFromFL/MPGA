package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestINIRoundTrip(t *testing.T) {
	// A supplementary-plane character exercises UTF-16 surrogate pairs.
	for _, tc := range []struct {
		name        string
		raw, edited []byte
	}{
		{"utf8", []byte("a\n🐧"), []byte("b\n🐧")},
		{"utf8-bom", []byte("\ufeffa\n🐧"), []byte("\ufeffb\n🐧")},
		{"utf16-le", []byte{0xff, 0xfe, 'a', 0, 10, 0, 0x3d, 0xd8, 0x27, 0xdc}, []byte{0xff, 0xfe, 'b', 0, 10, 0, 0x3d, 0xd8, 0x27, 0xdc}},
		{"utf16-be", []byte{0xfe, 0xff, 0, 'a', 0, 10, 0xd8, 0x3d, 0xdc, 0x27}, []byte{0xfe, 0xff, 0, 'b', 0, 10, 0xd8, 0x3d, 0xdc, 0x27}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, err := decodeINI(tc.raw)
			if err != nil || text != "a\n🐧" {
				t.Fatalf("decode %q: %v", text, err)
			}
			unchanged, err := encodeINI(tc.raw, "a\r\n🐧")
			if err != nil || !bytes.Equal(unchanged, tc.raw) {
				t.Fatalf("unchanged bytes %x: %v", unchanged, err)
			}
			changed, err := encodeINI(tc.raw, "b\r\n🐧")
			if err != nil || !bytes.Equal(changed, tc.edited) {
				t.Fatalf("edited bytes %x: %v", changed, err)
			}
		})
	}
}

func TestINIRejectDataLoss(t *testing.T) {
	for _, raw := range [][]byte{
		{0xff}, {0xff, 0xfe, 1}, {0xfe, 0xff, 0xdc, 0}, {0xff, 0xfe, 0, 0xd8, 1, 0},
		{0xff, 0xfe, 0, 0}, {0x42, 0x00, 0x71}, {0xc3, 0x28}, {0x09, 0x01},
	} {
		if _, err := decodeINI(raw); err == nil {
			t.Errorf("decoded invalid data %x", raw)
		}
		if _, err := encodeINI(raw, "good"); err == nil {
			t.Errorf("overwrote invalid source %x", raw)
		}
		if _, err := encodeINI([]byte("good"), string(raw)); err == nil {
			t.Errorf("accepted invalid edit %x", raw)
		}
	}
}

func TestINILineEndings(t *testing.T) {
	for _, tc := range []struct{ old, edit, want string }{
		{"A\r\nB\r\n", "A\nZ\n", "A\r\nZ\r\n"},
		{"A\nB\r\nC\rD", "A\r\nB\r\nC\r\nD", "A\nB\r\nC\rD"},
		{"A\nB\r\nC\rD", "A\r\nX\r\nB\r\nC\r\nD", "A\nX\nB\r\nC\rD"},
		{"A\nB\r\nC\rD", "A\r\nC\r\nD", "A\nC\rD"},
		{"A\nB", "A\r\nB\r\n", "A\nB\n"},
		{"A\nB\n", "A\r\nB", "A\nB"},
		{"", "A\r\n", "A\r\n"},
		{"A\n", "", ""},
	} {
		got, err := encodeINI([]byte(tc.old), tc.edit)
		if err != nil || string(got) != tc.want {
			t.Errorf("from %q got %q, want %q: %v", tc.old, got, tc.want, err)
		}
	}
}

const iniSpace = "ActionMappings=(ActionName=\"Jump\",bShift=False,bCtrl=False,bAlt=False,bCmd=False,Key=SpaceBar)"
const iniWheel = "ActionMappings=(ActionName=\"Jump\",bShift=False,bCtrl=False,bAlt=False,bCmd=False,Key=MouseScrollDown)"

func TestINIWheelJumpOnlyAddsMissingBindings(t *testing.T) {
	for _, end := range []string{"\n", "\r\n", "\r"} {
		before := strings.Join([]string{
			"; Keep comments 日本語", "[Other]", iniWheel, iniInputSection,
			";" + iniWheel, "ActionMappings=(ActionName=\"XBC_Jump\",Key=Gamepad_FaceButton_Bottom)",
			"ActionMappings=(ActionName=\"Jump\",Key=MouseScrollUp)",
			"ActionMappings=(Key=MouseScrollDown,bShift=True,ActionName=\"Jump\")",
			"  ActionMappings = ( Key = \"spacebar\", ActionName = \"jump\", bCtrl=0 ) ; retain",
		}, end)
		after := end + "AxisMappings=(AxisName=\"MoveForward\",Key=W)" + end + "[Next]" + end + "; no final newline"
		input := before + after
		if wheelJumpEnabled(input) {
			t.Fatal("mistook a comment, another section or a modified binding for Jump")
		}
		out, err := enableWheelJump(input)
		if err != nil || out != before+end+"  "+iniWheel+after {
			t.Fatalf("unexpected change %q: %v", out, err)
		}
		if !wheelJumpEnabled(out) {
			t.Fatal("preset missing")
		}
		if again, err := enableWheelJump(out); err != nil || again != out {
			t.Fatal("preset is not idempotent")
		}
	}
}

func TestINIWheelJumpDefaultAndOverrides(t *testing.T) {
	other := "ActionMappings=(ActionName=\"Crouch, toggle\",Key=C)"
	for _, tc := range []struct{ saved, added string }{
		{other, "\n" + iniSpace + "\n" + iniWheel},
		{iniWheel, "\n" + iniSpace},
		{iniSpace, "\n" + iniWheel},
		{"+" + iniSpace + "\n+" + iniWheel, ""},
		{"+" + iniSpace + "\n+" + iniWheel + "\n-" + iniWheel, "\n+" + iniWheel},
		{"+" + iniSpace + "\n!ActionMappings=ClearArray\n+" + other, "\n+" + iniSpace + "\n+" + iniWheel},
		{"ActionMappings=(ActionName=Jump,Key=J)", "\n" + iniSpace + "\n" + iniWheel},
	} {
		input := iniInputSection + "\n" + tc.saved
		out, err := enableWheelJump(input)
		if err != nil || out != input+tc.added || !wheelJumpEnabled(out) || strings.Contains(out, "MouseScrollUp") {
			t.Errorf("unexpected mapping result %q: %v", out, err)
		}
	}
}

func TestINIPresetRefusesUnsafeOverrides(t *testing.T) {
	for _, input := range []string{
		"", "[Other]\n" + iniSpace, iniInputSection + "\n;" + iniSpace,
		iniInputSection + "\n" + iniSpace + "\n!ActionMappings=ClearArray",
		iniInputSection + "\n" + iniSpace + "\n" + iniInputSection,
		iniInputSection + "\nActionMappings=(ActionName=Zoom,Key=MouseScrollDown)",
		iniInputSection + "\nActionMappings=(ActionName=Pause,Key=SpaceBar)",
		iniInputSection + "\nActionMappings=(ActionName=Jump,Key=X,Key=SpaceBar)",
		iniInputSection + "\nActionMappings=(ActionName=Jump,Key=SpaceBar",
		iniInputSection + "\nActionMappings=(ActionName=Jump,bAlt=maybe,Key=SpaceBar)",
	} {
		out, err := enableWheelJump(input)
		if err == nil || out != input || wheelJumpEnabled(input) {
			t.Errorf("unsafe change to %q: %q, %v", input, out, err)
		}
	}
}
