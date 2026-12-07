package main

import (
	"errors"
	"os"
	"testing"
)

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestValidateDocument(t *testing.T) {
	pngBytes := mustRead(t, "dummy.png")
	pdfBytes := mustRead(t, "dummy.pdf")
	pdfWithInsertedBytes := append(append([]byte{}, pdfBytes[:100]...), append([]byte("junk"), pdfBytes[100:]...)...)

	testCases := []struct {
		name     string
		body     []byte
		wantType string
	}{
		{"valid png", pngBytes, "image/png"},
		{"valid pdf", pdfBytes, "application/pdf"},
		{"corrupt pdf from upstream", mustRead(t, "corrupt-dummy.pdf"), ""},
		{"truncated png", pngBytes[:len(pngBytes)-100], ""},
		{"truncated pdf", pdfBytes[:len(pdfBytes)-100], ""},
		{"pdf with shifted offsets", pdfWithInsertedBytes, ""},
		{"empty body", nil, ""},
		{"html error page", []byte("<html>oops</html>"), ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			gotType, err := validateDocument(testCase.body)
			if testCase.wantType == "" {
				if !errors.Is(err, errInvalidDocument) {
					t.Fatalf("want errInvalidDocument, got type=%q err=%v", gotType, err)
				}
				return
			}
			if err != nil || gotType != testCase.wantType {
				t.Fatalf("want %q, got %q (err=%v)", testCase.wantType, gotType, err)
			}
		})
	}
}
