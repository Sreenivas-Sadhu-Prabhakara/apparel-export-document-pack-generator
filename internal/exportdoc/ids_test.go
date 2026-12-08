package exportdoc

import "testing"

func TestCheckGSTIN(t *testing.T) {
	// Published GSTINs whose check characters are known to be valid.
	for _, g := range []string{"27AAPFU0939F1ZV", "29AAGCB7383J1Z4", "07AAGFF2194N1Z1", "33ABCDE1234F1Z7", " 27aapfu0939f1zv "} {
		if err := CheckGSTIN(g); err != nil {
			t.Errorf("%s: %v", g, err)
		}
	}
	bad := map[string]string{
		"27AAPFU0939F1ZW":  "wrong check character",
		"27AAPFU0939F1Z":   "too short",
		"AAAAPFU0939F1ZV":  "no state code",
		"271234567890 1ZV": "PAN not shaped",
		"27AAPFU09391F1ZV": "too long",
	}
	for g, why := range bad {
		if err := CheckGSTIN(g); err == nil {
			t.Errorf("%s should fail (%s)", g, why)
		}
	}
	// a single transposition is caught
	if err := CheckGSTIN("27AAPFU9039F1ZV"); err == nil {
		t.Error("transposed digits should fail the check character")
	}
}

func TestCheckIEC(t *testing.T) {
	for _, ok := range []string{"ABCDE1234F", "0123456789", "abcde1234f"} {
		if err := CheckIEC(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ABCDE1234", "ABCDE-1234", "ABCDE1234FG"} {
		if err := CheckIEC(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if !isPAN("ABCDE1234F") || isPAN("0123456789") || isPAN("ABCD12345F") {
		t.Error("isPAN wrong")
	}
}

func TestCheckHS(t *testing.T) {
	if err := CheckHS("61091000"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "610910", "6109.10.00", "6109100A", "610910000"} {
		if err := CheckHS(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if HSChapter("61091000") != "61" || HSChapter("6") != "" {
		t.Error("HSChapter")
	}
	if HeadingHint("61091000") == "" || HeadingHint("99999999") != "" || HeadingHint("61") != "" {
		t.Error("HeadingHint")
	}
}
