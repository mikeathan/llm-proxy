package scriptbuild

import "llm-proxy/models"

// call is what is known of the question the model is answering: which model it is, how much it has written, and the provider's own count once that came.
type call struct {
	model             string
	reasoning, answer int
	used              *models.TokenUsage
}

// note keeps what an Update says of the call.
func (c *call) note(u Update) {
	if u.Model != "" {
		c.model = u.Model
	}
	if u.Used != nil {
		c.used = u.Used
	}
	c.reasoning, c.answer = max(c.reasoning, u.Reasoning), max(c.answer, u.Answer)
}

// addUse adds what a question took to the build's sum: the provider's count, or one worked out from the texts. A question that failed before anything came back
// took nothing that is known of.
func (s *Service) addUse(b *build, promptBytes int, text string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := b.call
	b.call = call{}
	took := models.TokenUsage{}
	switch {
	case c.used != nil:
		took = *c.used
	case err != nil && c.reasoning+c.answer == 0:
		return
	default:
		took.PromptTokens = promptBytes / models.BytesPerToken
		took.CompletionTokens = c.reasoning/models.BytesPerToken + max(c.answer, len(text))/models.CodeBytesPerToken
	}
	sum := models.BuildUse{}
	if b.use != nil {
		sum = *b.use
	}
	sum.Model = c.model
	sum.PromptTokens += took.PromptTokens
	sum.CompletionTokens += took.CompletionTokens
	sum.Estimated = sum.Estimated || c.used == nil
	b.use = &sum // a new one each time: a View that was handed out keeps its own
}

// tokensOf is about how many tokens the characters of a stage are; the provider's own count comes only when the reply has ended.
func tokensOf(stage Stage, chars int) int {
	if stage == StageWriting {
		return chars / models.CodeBytesPerToken
	}
	return chars / models.BytesPerToken
}
