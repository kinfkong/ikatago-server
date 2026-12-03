package precache

type PrecacheCommand struct {
	Cmd     string   `json:"cmd"`
	GtpCmds []string `json:"gtpCmds"`
}
