package services

import "testing"

func TestDetectFormat(t *testing.T) {
	tests := map[string]string{
		"photo.PNG":      "png",
		"photo.jpeg":     "jpg",
		"backup.tar.gz":  "tar.gz",
		"backup.tgz":     "tar.gz",
		"log.gz":         "gz",
		"report.v2.docx": "docx",
		"README":         "",
	}
	for name, want := range tests {
		if got := DetectFormat(name); got != want {
			t.Errorf("DetectFormat(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCanConvert(t *testing.T) {
	tests := []struct {
		input, output string
		want          bool
	}{
		{"png", "jpg", true},
		{"png", "pdf", true},
		{"svg", "png", true},
		{"rar", "zip", true},
		{"png", "png", false}, // same format
		{"png", "mp3", false}, // different category
		{"png", "svg", false}, // can't be created
		{"zip", "rar", false}, // can't be created
		{"exe", "zip", false},
		{"", "", false},
	}
	for _, tt := range tests {
		if got := CanConvert(tt.input, tt.output); got != tt.want {
			t.Errorf("CanConvert(%q, %q) = %v, want %v", tt.input, tt.output, got, tt.want)
		}
	}
}
