package review

import (
	"path/filepath"

	"github.com/hung-eggie-do-covergo/tldp/internal/store"
)

// Comment is about a line, a file (Code is "") or the whole change (File is ""). Lost: its line has changed since.
type Comment struct {
	File  string `json:"file"`
	Place string `json:"place"` // what to tell the agent
	At    string `json:"at"`    // the line it hangs under
	Code  string `json:"code"`
	Text  string `json:"text"`
	Lost  bool   `json:"lost"`
}

// Draft is what is kept of a review until it is sent. Seen: file -> hash of the diff that was reviewed.
type Draft struct {
	Comments []*Comment        `json:"comments"`
	Seen     map[string]string `json:"seen"`
}

func Drafts(d string) map[string]Draft {
	at, kept := filepath.Join(d, ".review.json"), map[string]Draft{}
	if !store.Load(at, &kept) {
		kept = map[string]Draft{}
	}
	return kept
}

func saveDraft(d, tree string, draft Draft) error {
	kept := Drafts(d)
	if draft.Comments == nil {
		draft.Comments = []*Comment{}
	}
	kept[tree] = draft
	return store.Save(filepath.Join(d, ".review.json"), kept)
}
