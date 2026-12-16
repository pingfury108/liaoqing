//go:build !windows

package wx

import "os"

func platformHome() (string, error) {
	return os.UserHomeDir()
}

func discoverPlatformAccounts(home string) ([]Root, error) {
	return discoverIn(home)
}
