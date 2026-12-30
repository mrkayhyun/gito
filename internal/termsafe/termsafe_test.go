package termsafe

import "testing"

func TestStrip(t *testing.T) {
	cases := map[string]string{
		"plain":                           "plain",
		"한글 ok\ttab\nline":                "한글 ok\ttab\nline",
		"a\x1b]52;c;SGVsbG8=\x07b":        "ab",        // OSC 52 clipboard write, BEL terminated
		"a\x1b]0;title\x1b\\b":            "ab",        // OSC title, ST terminated
		"a\x1b[2Jb":                       "ab",        // clear screen
		"a\x1b[31mred\x1b[0m":             "ared",      // SGR is removed too
		"a\x1bPq#0;2;0;0;0\x1b\\b":        "ab",        // DCS (sixel)
		"a\x1b7b\x1b8":                    "ab",        // two-byte save/restore cursor
		"over\rwrite":                     "overwrite", // carriage return
		"bell\x07 bs\x08 del\x7f":         "bell bs del",
		"c1 \u009b2J csi":                 "c1 2J csi", // 8-bit CSI as UTF-8
		"cut\x1b":                         "cut",
		"cut\x1b[12":                      "cut",
		"cut\x1b]52;c;unterminated":       "cut",
		"\xff\xfeinvalid utf8 kept as is": "\xff\xfeinvalid utf8 kept as is",
	}
	for in, want := range cases {
		if got := Strip(in); got != want {
			t.Errorf("Strip(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKeepSGR(t *testing.T) {
	cases := map[string]string{
		"\x1b[1;31mbold red\x1b[m":      "\x1b[1;31mbold red\x1b[m",
		"\x1b[38;2;10;20;30mrgb\x1b[0m": "\x1b[38;2;10;20;30mrgb\x1b[0m",
		"\x1b[38:5:208mcolon\x1b[0m":    "\x1b[38:5:208mcolon\x1b[0m",
		"a\x1b]52;c;SGVsbG8=\x07b":      "ab",
		"a\x1b]8;;https://x\x1b\\link":  "alink", // OSC 8 hyperlink
		"a\x1b[2J\x1b[Hb":               "ab",    // CSI that is not SGR
		"a\x1b[?1049hb":                 "ab",    // private mode (alt screen)
		"a\x1b[>4mb":                    "ab",    // private SGR-like (modifyOtherKeys)
		"a\x1b[1 mb":                    "ab",    // intermediate byte
		"line1\r\nline2":                "line1\nline2",
		"tab\tkeep":                     "tab\tkeep",
	}
	for in, want := range cases {
		if got := KeepSGR(in); got != want {
			t.Errorf("KeepSGR(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKeepSGRIdempotent(t *testing.T) {
	in := "x\x1b[1mbold\x1b[0m\x1b]52;c;AA\x07\x1b[2Jy"
	once := KeepSGR(in)
	if twice := KeepSGR(once); twice != once {
		t.Errorf("not idempotent: %q then %q", once, twice)
	}
}
