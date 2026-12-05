package memorycapture

import "context"

// Created names one entry a capture made, so the chat can offer to take it back.
type Created struct {
	Workspace string
	ID        int64
	Text      string
}

// Result is what Capture did for one message.
type Result struct {
	// Saved holds the text of each fact that was created or updated; an already-saved fact is not reported.
	Saved []string
	// Created is the part of Saved that made a new entry. A fact that replaced a similar one is not here: undoing it by
	// deleting the entry would destroy the older memory it was merged into.
	Created []Created
	// Failed counts facts the store refused. The caller logs it; capture never fails the run it belongs to.
	Failed int
}

// Capture saves the explicit requests in message. Nil collaborators make it inert, so a caller without memory needs no check.
func Capture(ctx context.Context, ex *Extractor, lib Library, workspaceID, message string) Result {
	var res Result
	if ex == nil || lib == nil {
		return res
	}
	for _, c := range ex.Extract(message) {
		receipt, err := lib.Save(ctx, workspaceID, c)
		switch {
		case err != nil:
			res.Failed++
		case receipt.Outcome != OutcomeDuplicate:
			res.Saved = append(res.Saved, c.Content)
			if receipt.Outcome == OutcomeCreated && receipt.ID != 0 {
				res.Created = append(res.Created, Created{Workspace: receipt.Workspace, ID: receipt.ID, Text: c.Content})
			}
		}
	}
	return res
}
