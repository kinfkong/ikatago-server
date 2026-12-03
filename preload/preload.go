package preload

import (
	"io"
	"sync"

	"github.com/kinfkong/ikatago-server/utils"
)

type BufferedOutputItem struct {
	Where string
	Data  []byte
}
type PreloadInfo struct {
	Key            string               `json:"key"`
	Attached       bool                 `json:"attached"`
	mu             sync.Mutex           `json:"-"`
	BufferedOutput []BufferedOutputItem `json:"-"`
	Cmd            *utils.ExtendedCmd   `json:"-"`
	AttachedCmd    *utils.ExtendedCmd   `json:"-"`
	StdinReader    *io.PipeReader       `json:"-"`
	StdoutReader   io.ReadCloser        `json:"-"`
	StderrReader   io.ReadCloser        `json:"-"`
	StdinWriter    *io.PipeWriter       `json:"-"`
}

func (p *PreloadInfo) CleanUp() {
	if p.StdinReader != nil {
		p.StdinReader.Close()
	}
	if p.StderrReader != nil {
		p.StderrReader.Close()
	}
	if p.StdinWriter != nil {
		p.StdinWriter.Close()
	}
	if p.StdoutReader != nil {
		p.StdoutReader.Close()
	}
}

func (p *PreloadInfo) AppendBufferedOutput(where string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.BufferedOutput = append(p.BufferedOutput, BufferedOutputItem{
		Where: where,
		Data:  data,
	})
}
