package transport

import (
	"fmt"
	"strings"

	"github.com/sahil-ramagiri/toss/internal/proto"
)

// Port is the default virtual TCP port used on tailcat.
const Port = proto.DefaultPort

// ListenAddr returns the tailcat listener address string.
func ListenAddr() string {
	return fmt.Sprintf(":%d", Port)
}

// CleanAddr trims whitespace and any leading '#' from a share string.
func CleanAddr(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	return strings.TrimSpace(s)
}
