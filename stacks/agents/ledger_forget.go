package agents

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// forgetRemoved deletes a removed item for good (DELETE RouteChanges, its kind and name in the query): every entry of it leaves the ledger, not only the
// removal, since an older one still holds a copy and would come to look like its latest change. A widget's code goes with it when nothing else names it,
// and a script leaves the shelf a chat card restores from. It is an ordinary signed-in write, as a removal is; an item that is saved is refused.
func (s *Stack) forgetRemoved(ctx context.Context, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	kind, name := query.Get("kind"), query.Get("name")
	key := keyOf(kind)
	if err != nil || key == "" || name == "" {
		return failure(http.StatusBadRequest, "name the removed item by its kind and name")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	if isSaved(set, key, name) {
		return failure(http.StatusConflict, "it is saved again: remove it first")
	}
	found, err := s.led.forget(key, name)
	if err != nil {
		return failure(http.StatusInternalServerError, "failed to delete it: nothing was changed")
	}
	shelf := slices.DeleteFunc(slices.Clone(set.RemovedScripts), func(sc savedScript) bool { return key == ledgerScripts && sc.ID == name })
	if len(shelf) != len(set.RemovedScripts) {
		found = true
		if err := s.persistScripts(ctx, set.Scripts, shelf); err != nil {
			return failure(http.StatusInternalServerError, "failed to delete the script's copy: try again")
		}
	}
	if !found {
		return failure(http.StatusNotFound, "that item is no longer kept")
	}
	if key == ledgerPanels {
		s.sweepWidgets(set.Panels)
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}

func keyOf(kind string) string {
	for _, key := range []string{ledgerSources, ledgerPanels, ledgerScripts} {
		if kindOf(key) == kind {
			return key
		}
	}
	return ""
}

func isSaved(set settings, key, name string) bool {
	switch key {
	case ledgerPanels:
		return slices.ContainsFunc(set.Panels, func(p panels.Panel) bool { return p.ID == name })
	case ledgerScripts:
		return slices.ContainsFunc(set.Scripts, func(sc savedScript) bool { return sc.ID == name })
	}
	return slices.ContainsFunc(set.Sources, func(src sources.Source) bool { return src.Name == name })
}

// forget drops every entry of one item; found says whether there was any.
func (l *ledger) forget(key, name string) (found bool, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	doc, err := l.read()
	if err != nil {
		return false, err
	}
	before := len(doc.Changes)
	doc.Changes = slices.DeleteFunc(doc.Changes, func(c change) bool { return c.Key == key && c.Name == name })
	if len(doc.Changes) == before {
		return false, nil
	}
	return true, l.write(doc)
}
