package main

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

var errInvalidDocument = errors.New("invalid document")

var (
	pngSignature = []byte("\x89PNG\r\n\x1a\n")
	pngTrailer   = []byte("IEND\xaeB`\x82")
	pdfSignature = []byte("%PDF-")
	// An xref stream (PDF 1.5+) starts with an indirect object header, e.g. "12 0 obj".
	pdfObjectHeaderPattern = regexp.MustCompile(`^\d+\s+\d+\s+obj\b`)
)

// validateDocument checks that body is a well-formed PNG or PDF and returns its MIME type.
// The type is derived from the bytes, not from the upstream Content-Type header.
func validateDocument(body []byte) (string, error) {
	switch {
	case bytes.HasPrefix(body, pngSignature):
		if !bytes.HasSuffix(body, pngTrailer) {
			return "", fmt.Errorf("%w: png is missing its IEND trailer", errInvalidDocument)
		}
		return "image/png", nil
	case bytes.HasPrefix(body, pdfSignature):
		if err := validatePDF(body); err != nil {
			return "", err
		}
		return "application/pdf", nil
	default:
		return "", fmt.Errorf("%w: unrecognised format", errInvalidDocument)
	}
}

// validatePDF checks that the startxref offset in the trailer points at a cross-reference
// section. Byte-level corruption earlier in the file shifts offsets and breaks this check.
func validatePDF(body []byte) error {
	tail := body[max(0, len(body)-1024):]

	eofIndex := bytes.LastIndex(tail, []byte("%%EOF"))
	if eofIndex < 0 {
		return fmt.Errorf("%w: pdf is missing %%%%EOF", errInvalidDocument)
	}
	startxrefIndex := bytes.LastIndex(tail[:eofIndex], []byte("startxref"))
	if startxrefIndex < 0 {
		return fmt.Errorf("%w: pdf is missing startxref", errInvalidDocument)
	}
	startxrefValue := bytes.Fields(tail[startxrefIndex+len("startxref") : eofIndex])
	if len(startxrefValue) != 1 {
		return fmt.Errorf("%w: pdf has a malformed startxref", errInvalidDocument)
	}
	offset, err := strconv.Atoi(string(startxrefValue[0]))
	if err != nil || offset < 0 || offset >= len(body) {
		return fmt.Errorf("%w: pdf startxref offset is out of range", errInvalidDocument)
	}

	xrefSection := body[offset:]
	if bytes.HasPrefix(xrefSection, []byte("xref")) ||
		pdfObjectHeaderPattern.Match(xrefSection[:min(len(xrefSection), 32)]) {
		return nil
	}
	return fmt.Errorf("%w: pdf startxref does not point at a cross-reference section", errInvalidDocument)
}
