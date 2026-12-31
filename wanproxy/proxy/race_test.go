//go:build race

package proxy

func init() {
	// Rolling-window scans instrument every byte in the multi-hop fixtures.
	transferTimeoutScale = 10
}
