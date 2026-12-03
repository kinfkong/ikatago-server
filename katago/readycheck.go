package katago

import (
	"strings"
	"sync"
)

type ReadyChecker struct {
	Ready           bool
	OnReady         func()
	Where           string
	Characteristics string
	content         string
	dataLock        sync.Mutex
}

func (c *ReadyChecker) AppendContent(where string, content string) {
	c.dataLock.Lock()
	defer c.dataLock.Unlock()
	if where == c.Where && !c.Ready {
		c.content = c.content + content
		if strings.Contains(c.content, c.Characteristics) {
			c.Ready = true
			if c.OnReady != nil {
				c.OnReady()
			}
		}
		if len(c.content) > 1024*10 {
			c.content = c.content[len(c.content)-1024*10:]
		}
	}
}
