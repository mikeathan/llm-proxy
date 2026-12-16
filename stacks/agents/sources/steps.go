package sources

import (
	"net/url"

	"llm-proxy-stacks/agents/mcpclient"
)

// validateSignIn checks the places a read fills from the sign-in: {auth:name} needs a source that signs in with steps (ADR-0149).
func (s Source) validateSignIn(_ *url.URL) error {
	for _, r := range s.Reads {
		if names := authNames(r); len(names) > 0 && s.Auth.Kind != mcpclient.AuthSteps {
			return invalid("the read %q has {auth:%s}: a sign-in value belongs to a source that signs in with steps", r.Name, cutText(names[0], 20))
		}
	}
	return nil
}
