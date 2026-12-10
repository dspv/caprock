//go:build !windows

package userenv

import "errors"

func readRegistryPath() (string, error) { return "", errors.New("no registry here") }

func writeUserPath(func(string) (string, bool)) (bool, error) {
	return false, errors.New("the user PATH in the registry is Windows's")
}
