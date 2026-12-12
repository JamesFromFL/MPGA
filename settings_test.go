package main

import "testing"

func TestEditSingleSetting(t *testing.T) {
	s := "; Title\r\n[One]\r\n Name = first ; comment\r\n Name = \"two ; two\"\r\n[Two]\nName=3\nBlank=\n"
	fields := parseSettings(s)
	if len(fields) != 4 || fields[2].section != "Two" || fields[0].key != "Name" {
		t.Fatal(fields)
	}
	s = changeValue(s, fields, 0, "a much longer value")
	s = changeValue(s, fields, 3, "ready")
	s = changeValue(s, fields, 1, "OK")
	if s != "; Title\r\n[One]\r\n Name = a much longer value ; comment\r\n Name = OK\r\n[Two]\nName=3\nBlank=ready\n" {
		t.Fatal(s)
	}
}
