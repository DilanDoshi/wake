package daemon

import (
	"os"
	"path/filepath"
	"strings"
)

// removeIfPresent removes a file, and a file already gone is no failure.
func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// removeCloudDir removes what Wake put in its cloud directory - the copies of conversations,
// the folders it works in - and then the directory if that left it empty. Never the tree: the
// name is a plain word, and a hand-set socket can sit beside a directory somebody else made.
func removeCloudDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir() && (e.Name() == cloudWorkDirName):
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		case !e.IsDir() && (strings.HasSuffix(e.Name(), ".jsonl") || strings.HasSuffix(e.Name(), ".jsonl.new")):
			if err := removeIfPresent(path); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
		return nil // something of somebody else's is in it: left, with the directory
	}
	return nil
}
