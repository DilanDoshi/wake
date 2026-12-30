package daemon

import "os"

// removeIfPresent removes a file, and a file already gone is no failure.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
