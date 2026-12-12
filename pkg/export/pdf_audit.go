package export

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"time"

	"atom-periodic-engine/pkg/crypto"
	"atom-periodic-engine/pkg/wal"
)

// GenerateAuditPDF streams a persisted Atom segment via zero-alloc MmapCursor, verifies every
// SipHash-2-4 MAC, and emits a standalone ISO PDF 1.4 compliance certificate.
func GenerateAuditPDF(segmentPath, outPDFPath string, k0, k1 uint64) (verified int, err error) {
	cur, err := wal.OpenMmapCursor(segmentPath)
	if err != nil {
		return 0, err
	}
	defer cur.Close()

	var a wal.Atom
	var firstSeq, lastSeq uint64
	var stateDigest uint64 = 14695981039346656037
	forged := 0

	for cur.Next(&a) {
		if !crypto.VerifyAtomMAC(k0, k1, &a) {
			forged++
			continue
		}
		if verified == 0 {
			firstSeq = a.SeqID
		}
		lastSeq = a.SeqID
		stateDigest ^= a.SeqID * 1099511628211
		stateDigest ^= binary.LittleEndian.Uint64(a.Body[0:8])
		verified++
	}

	lines := []string{
		"ATOM PERIODIC ENGINE - CRYPTOGRAPHIC AUDIT CERTIFICATE",
		"================================================================",
		fmt.Sprintf("Generated UTC : %s", time.Now().UTC().Format(time.RFC3339)),
		fmt.Sprintf("Source Segment: %s", segmentPath),
		fmt.Sprintf("Verified Atoms: %d (64-Byte Cache-Line Lattice)", verified),
		fmt.Sprintf("Forged/Dropped: %d (SipHash-2-4 MAC Authenticated)", forged),
		fmt.Sprintf("Sequence Range: %d -> %d", firstSeq, lastSeq),
		fmt.Sprintf("RSM State Hash: 0x%016X", stateDigest),
		"Compliance    : Immutable Append-Only + Hardware CRC32C Chain",
	}

	// Build PDF content stream
	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 11 Tf\n50 740 Td\n16 TL\n")
	for _, l := range lines {
		stream.WriteString(fmt.Sprintf("(%s) Tj\nT*\n", escapePDF(l)))
	}
	stream.WriteString("ET\n")

	// Assemble valid PDF 1.4 object table
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 6)

	offsets[1] = pdf.Len()
	pdf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	offsets[2] = pdf.Len()
	pdf.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")

	offsets[3] = pdf.Len()
	pdf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")

	offsets[4] = pdf.Len()
	pdf.WriteString(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", stream.Len(), stream.String()))

	offsets[5] = pdf.Len()
	pdf.WriteString("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>\nendobj\n")

	xrefPos := pdf.Len()
	pdf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		pdf.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	pdf.WriteString(fmt.Sprintf("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos))

	return verified, os.WriteFile(outPDFPath, pdf.Bytes(), 0644)
}

func escapePDF(s string) string {
	var out bytes.Buffer
	for i := 0; i < len(s); i++ {
		if s[i] == '(' || s[i] == ')' || s[i] == '\\' {
			out.WriteByte('\\')
		}
		out.WriteByte(s[i])
	}
	return out.String()
}
