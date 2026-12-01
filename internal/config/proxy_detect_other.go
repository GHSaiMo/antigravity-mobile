//go:build !windows

package config

import "net/url"

func detectSystemProxy() *url.URL {
	return nil
}
