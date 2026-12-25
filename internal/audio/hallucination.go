package audio

import "regexp"

// Whisper invents these subtitle credits when it hears only noise
var hallucination = regexp.MustCompile(`(?i)^\W*(\(c\)\s*)?(tv gelderland|ondertitel(s|ing|d)\b.*(door|ingediend|amara|tv|nederland)|.*amara\.org|untertitel.*(zdf|amara)|sous-titr\S* .*(amara|par)|subtitles by).*$`)

func isHallucination(text string) bool {
	return hallucination.MatchString(text)
}

// Pending counts the speakers whose words still have to become text
func (p *AsyncProcessor) Pending() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	n := 0
	for _, buffer := range p.buffers {
		if buffer.Pending() {
			n++
		}
	}
	return n
}
