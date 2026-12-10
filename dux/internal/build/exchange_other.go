//go:build !(linux && (amd64 || arm64))

package build

func exchangePaths(a, b string) bool {
	return false
}
