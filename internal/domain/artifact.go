package domain

import "time"

type RenderedArtifactID string

type RenderedArtifact struct {
	ID               RenderedArtifactID
	LetterID         LetterID
	UserID           UserID
	Format           string
	ContentHash      string
	PageCount        int
	WrittenPageCount int
	ByteCount        int
	Content          []byte
	PreviewLines     []string
	CreatedAt        time.Time
}

func NewRenderedArtifact(letter Letter, format, contentHash string, pageCount int, content []byte, previewLines []string) RenderedArtifact {
	return RenderedArtifact{
		LetterID:         letter.ID,
		UserID:           letter.UserID,
		Format:           format,
		ContentHash:      contentHash,
		PageCount:        pageCount,
		WrittenPageCount: pageCount,
		ByteCount:        len(content),
		Content:          copyBytes(content),
		PreviewLines:     copyStrings(previewLines),
	}
}

func NewRenderedMailpieceArtifact(letter Letter, format, contentHash string, mailpiecePageCount, writtenPageCount int, content []byte, previewLines []string) RenderedArtifact {
	artifact := NewRenderedArtifact(letter, format, contentHash, mailpiecePageCount, content, previewLines)
	artifact.WrittenPageCount = writtenPageCount
	return artifact
}

func (a RenderedArtifact) Valid() bool {
	return a.LetterID != "" &&
		a.UserID != "" &&
		a.Format != "" &&
		a.ContentHash != "" &&
		a.PageCount > 0 &&
		a.CustomerPageCount() > 0 &&
		a.CustomerPageCount() <= a.PageCount &&
		a.ByteCount == len(a.Content) &&
		len(a.Content) > 0
}

func (a RenderedArtifact) CustomerPageCount() int {
	if a.WrittenPageCount > 0 {
		return a.WrittenPageCount
	}
	return a.PageCount
}

func (a RenderedArtifact) Clone() RenderedArtifact {
	a.Content = copyBytes(a.Content)
	a.PreviewLines = copyStrings(a.PreviewLines)
	return a
}

func copyBytes(in []byte) []byte {
	if in == nil {
		return nil
	}
	out := make([]byte, len(in))
	copy(out, in)
	return out
}

func copyStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}
