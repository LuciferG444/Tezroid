package voice

// Voice is one of the Kokoro voices (Apache 2.0 licence).
type Voice struct {
	SID    int    `json:"id"`
	Name   string `json:"name"`
	About  string `json:"about"`
	Gender string `json:"gender"`
	Lang   string `json:"lang"`
}
